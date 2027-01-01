package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"hermes/internal/api"
	"hermes/internal/auth"
	"hermes/internal/catalog"
	"hermes/internal/coverid"
	"hermes/internal/coverqueue"
	"hermes/internal/database"
	"hermes/internal/downloads"
	"hermes/internal/lore"
	"hermes/internal/metadata"
	"hermes/internal/metadataqueue"
	"hermes/internal/offline"
	"hermes/internal/organize"
)

// listenAddress returns the configured HTTP listening address.
// Preserves the original port when no override is provided.
func listenAddress() string {
	address := strings.TrimSpace(os.Getenv("HERMES_ADDR"))

	if address == "" {
		if os.Getenv("HERMES_DEV_HTTP") == "1" {
			return "127.0.0.1:8099"
		}
		return "0.0.0.0:8099"
	}

	return address
}

// backgroundWorkers returns the configured background worker count.
// Invalid settings fall back to the resource-friendly default.
func backgroundWorkers() int {
	count, err := strconv.Atoi(
		os.Getenv("HERMES_BACKGROUND_WORKERS"),
	)

	if err != nil || count < 1 ||
		count > coverqueue.MaxWorkers {
		return coverqueue.DefaultWorkers
	}

	return count
}

// canonicalDatabasePath resolves the database location so
// equivalent directory paths share the same queue ownership lock.
func canonicalDatabasePath(filename string) (string, error) {
	absolute, err := filepath.Abs(filename)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(
		filepath.Dir(absolute), 0755,
	); err != nil {
		return "", err
	}

	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		return resolved, nil
	}

	if !os.IsNotExist(err) {
		return "", err
	}

	// Reject dangling database symlinks rather than locking
	// an incorrect database identity.
	if _, err := os.Lstat(absolute); err == nil {
		return "", fmt.Errorf(
			"unable to resolve database path",
		)
	} else if !os.IsNotExist(err) {
		return "", err
	}

	parent, err := filepath.EvalSymlinks(
		filepath.Dir(absolute),
	)

	if err != nil {
		return "", err
	}

	return filepath.Join(
		parent, filepath.Base(absolute),
	), nil
}

// run opens the library database, acquires exclusive queue
// ownership and manages HTTP and background worker lifecycles.
func waitForBackgroundStartup(
	ctx context.Context,
	delay time.Duration,
) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}

// errRestart asks main to start Hermes again with new databases.
var errRestart = errors.New("restart requested")

// databasePath returns a configured path or the default next to the
// library database.
func databasePath(variable, dbPath, name string) string {
	if path := strings.TrimSpace(os.Getenv(variable)); path != "" {
		return path
	}

	return filepath.Join(filepath.Dir(dbPath), name)
}

func run(ctx context.Context, filename string) error {
	if os.Getenv("HERMES_DEV_HTTP") == "1" {
		host, _, err := net.SplitHostPort(listenAddress())
		if err != nil || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
			return fmt.Errorf("HTTP development mode requires a loopback listener")
		}
	}
	var privateOrigins map[string]struct{}

	if auth.PrivateHTTPEnabled() {
		var err error
		privateOrigins, err = auth.PrivateHTTPOrigins()
		if err != nil {
			return err
		}
		log.Println("Private HTTP enabled; use trusted networks only")
	}

	dbPath, err := canonicalDatabasePath(filename)
	if err != nil {
		return err
	}

	// Acquire queue ownership before recovery or worker startup.
	release, err := coverqueue.AcquireOwnership(dbPath)
	if err != nil {
		return err
	}
	defer release()

	db, err := database.Open(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	// Recover generation tasks interrupted by an earlier shutdown.
	if err := database.RecoverCoverJobs(db); err != nil {
		return fmt.Errorf("recover cover jobs: %w", err)
	}

	if err := database.PruneStaleCoverJobs(db); err != nil {
		return fmt.Errorf("prune cover jobs: %w", err)
	}

	// Recover interrupted metadata extraction tasks.
	if err := database.RecoverMetadataJobs(db); err != nil {
		return fmt.Errorf("recover metadata jobs: %w", err)
	}

	if err := database.PruneMetadataJobs(
		db, metadata.ParserVersion,
	); err != nil {
		return fmt.Errorf("prune metadata jobs: %w", err)
	}

	// Try failed comics once per start: an update may be able to read them.
	if _, err := database.RetryFailedCoverJobs(db); err != nil {
		return fmt.Errorf("retry cover jobs: %w", err)
	}

	if _, err := database.RetryFailedMetadataJobs(
		db, metadata.ParserVersion,
	); err != nil {
		return fmt.Errorf("retry metadata jobs: %w", err)
	}

	dispatcher := coverqueue.NewDispatcher(db)

	handler := api.New(db)
	handler.SetCoverDispatcher(dispatcher)

	// Recover scheduling requests interrupted by a previous shutdown.
	if err := handler.RequestInitialCoverScheduling(); err != nil {
		return fmt.Errorf("startup cover scheduling: %w", err)
	}

	// Start the sequential background metadata worker.
	metadataWorker := metadataqueue.New(db)

	// Optional recognition of comics by their cover.
	var coverWorker *coverid.Worker
	recognizeCovers := os.Getenv("HERMES_COVER_RECOGNITION") == "1"

	catalogPath := databasePath("HERMES_METADATA_DB", dbPath, "hermes-metadata.db")
	listsPath := databasePath("HERMES_CATALOG_DIR", dbPath, "reading-lists")

	restart := make(chan struct{}, 1)
	downloadContext, stopDownloads := context.WithCancel(ctx)
	defer stopDownloads()

	handler.SetDownloads(downloads.New(
		downloadContext, catalogPath, listsPath,
		func() { restart <- struct{}{} },
	))

	if err := downloads.Activate(catalogPath); err != nil {
		log.Printf("Activate comic catalog: %v", err)
	}

	// Offline metadata is optional and independent of
	// the main library database and reader.
	if _, err := os.Stat(catalogPath); err != nil {
		log.Println("No comic catalog; administrators can download it under Settings, Databases")
	} else {
		provider, err := offline.Open(catalogPath)

		if err != nil {
			log.Printf("Offline metadata unavailable: %v", err)
		} else {
			defer provider.Close()

			metadataWorker.SetOfflineProvider(provider)
			handler.SetOfflineProvider(provider)

			log.Printf(
				"Offline metadata enabled: snapshot %s",
				provider.Snapshot,
			)

			if recognizeCovers {
				coverWorker, err = coverid.New(
					db, provider,
					os.Getenv("HERMES_GCD_USERNAME"),
					os.Getenv("HERMES_GCD_PASSWORD"),
				)

				if err != nil {
					return fmt.Errorf("cover recognition: %w", err)
				}

				handler.SetCoverRecognition(coverWorker)
			}
		}
	}

	if recognizeCovers && coverWorker == nil {
		log.Println("Cover recognition needs the comic catalog")
	}

	// Optional offline issue descriptions.
	if synopsisPath := strings.TrimSpace(
		os.Getenv("HERMES_SYNOPSIS_DB"),
	); synopsisPath != "" {
		provider, err := offline.OpenSynopsis(synopsisPath)

		if err != nil {
			log.Printf("Offline synopses unavailable: %v", err)
		} else {
			defer provider.Close()
			handler.SetSynopsisProvider(provider)
			log.Println("Offline comic synopses enabled")
		}
	}

	if loreDir := strings.TrimSpace(
		os.Getenv("HERMES_LORE_DIR"),
	); loreDir != "" {
		synchronizer, err := lore.NewSynchronizer(
			db, loreDir,
		)

		if err != nil {
			return fmt.Errorf(
				"initialize lore synchronization: %w", err,
			)
		}

		metadataWorker.SetLoreSynchronizer(synchronizer)

		log.Printf("Local lore synchronization: %s", loreDir)
	}

	if _, err := os.Stat(listsPath); err == nil {
		synchronizer, err := catalog.NewSynchronizer(
			db, listsPath,
		)

		if err != nil {
			return fmt.Errorf(
				"initialize catalog synchronization: %w", err,
			)
		}

		metadataWorker.SetCatalogSynchronizer(synchronizer)

		log.Printf(
			"External catalog synchronization: %s",
			listsPath,
		)
	}

	workerContext, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()

	count := backgroundWorkers()
	pool := coverqueue.New(db, count)
	workersDone := make(chan struct{})

	go func() {
		defer close(workersDone)
		if waitForBackgroundStartup(
			workerContext, 10*time.Second,
		) {
			log.Println("Cover generation startup grace completed")
			pool.Run(workerContext)
		}
	}()

	// Start asynchronous cover scheduling.

	dispatcherDone := make(chan struct{})

	go func() {
		defer close(dispatcherDone)
		if waitForBackgroundStartup(
			workerContext, 5*time.Second,
		) {
			log.Println("Cover scheduling startup grace completed")
			dispatcher.Run(workerContext)
		}
	}()

	metadataDone := make(chan struct{})
	analysisDone := make(chan struct{})
	go func() {
		defer close(analysisDone)
		if waitForBackgroundStartup(
			workerContext, 20*time.Second,
		) {
			log.Println("Omnibus analysis startup grace completed")
			handler.RunOmnibusAnalysis(workerContext)
		}
	}()

	go func() {
		defer close(metadataDone)
		if waitForBackgroundStartup(
			workerContext, 15*time.Second,
		) {
			log.Println("Metadata worker startup grace completed")

			if err := lore.ImportStoryOrders(
				workerContext, db, listsPath,
			); err != nil && workerContext.Err() == nil {
				log.Printf("Story orders: %v", err)
			}

			metadataWorker.Run(workerContext)
		}
	}()

	metronDone := make(chan struct{})

	go func() {
		defer close(metronDone)
		if coverWorker != nil && waitForBackgroundStartup(
			workerContext, 30*time.Second,
		) {
			coverWorker.RunMetron(workerContext, handler.MetronProvider)
		}
	}()

	coverMatchDone := make(chan struct{})

	go func() {
		defer close(coverMatchDone)
		if coverWorker != nil && waitForBackgroundStartup(
			workerContext, 25*time.Second,
		) {
			log.Println("Cover recognition started")
			coverWorker.Run(workerContext)
		}
	}()

	if os.Getenv("HERMES_ORGANIZE") == "1" {
		handler.AskForImports()
	}

	// Optional sorting of identified comics, needs write access.
	organizeDone := make(chan struct{})

	go func() {
		defer close(organizeDone)
		if os.Getenv("HERMES_ORGANIZE") == "1" && waitForBackgroundStartup(
			workerContext, 60*time.Second,
		) {
			log.Println("Organizing identified comics into Library")
			organize.Run(workerContext, db)
		}
	}()

	mux := http.NewServeMux()

	handler.Register(mux)

	httpHandler := withWebFrontend(mux)

	if privateOrigins != nil {
		httpHandler = auth.GuardPrivateHTTP(
			httpHandler,
			privateOrigins,
		)
	}

	server := &http.Server{
		Addr:              listenAddress(),
		Handler:           httpHandler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Println("HERMES LIBRARY SERVER")
	log.Printf("Database: %s", dbPath)
	log.Printf("Listening on %s", server.Addr)
	log.Printf("Background cover workers: %d", count)
	log.Printf("Metadata worker: enabled (parser v%d)", metadata.ParserVersion)

	serverDone := make(chan error, 1)

	go func() {
		serverDone <- server.ListenAndServe()
	}()

	var serverErr error
	restarting := false

	select {
	case <-restart:
		log.Println("Hermes restarts with new databases")
		restarting = true
	case <-ctx.Done():
		log.Println("Hermes shutdown requested")
	case serverErr = <-serverDone:
	}

	// Stop claiming new cover jobs before closing SQLite.
	stopWorkers()
	stopDownloads()

	shutdownContext, cancel := context.WithTimeout(
		context.Background(),
		65*time.Second,
	)
	defer cancel()

	shutdownErr := server.Shutdown(shutdownContext)
	if shutdownErr != nil {
		server.Close()
	}

	// Active background cover jobs may finish before exit.
	<-dispatcherDone
	<-workersDone
	<-metadataDone
	<-analysisDone
	<-coverMatchDone
	<-organizeDone
	<-metronDone

	log.Println("Background metadata worker stopped")

	log.Println("Background cover workers stopped")

	if serverErr != nil &&
		!errors.Is(serverErr, http.ErrServerClosed) {
		return serverErr
	}

	if restarting {
		return errRestart
	}

	return shutdownErr
}

// main validates arguments and handles operating-system
// shutdown signals.
//
// Authentication requires an explicitly configured browser origin;
// see docs/AUTHENTICATION.md for local setup and HTTPS configuration.
func main() {
	if len(os.Args) != 2 {
		log.Fatal("Usage: hermes-library <database-file>")
	}

	ctx, cancel := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer cancel()

	err := run(ctx, os.Args[1])

	// A new process starts without any state of the old one.
	if errors.Is(err, errRestart) {
		var program string

		if program, err = os.Executable(); err == nil {
			err = syscall.Exec(program, os.Args, os.Environ())
		}

		err = fmt.Errorf("please start Hermes again: %w", err)
	}

	if err != nil {
		log.Fatal(err)
	}
}
