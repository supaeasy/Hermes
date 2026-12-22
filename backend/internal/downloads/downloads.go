// Package downloads installs and updates the optional databases
// administrators request in the settings.
package downloads

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hermes/internal/offline"
)

const (
	catalogURL = "https://github.com/supaeasy/Hermes/releases/download/catalog/"
	listsURL   = "https://codeload.github.com/DieselTech/CBL-ReadingLists/tar.gz/"
	commitURL  = "https://api.github.com/repos/DieselTech/CBL-ReadingLists/commits/HEAD"

	pendingSuffix = ".new"
	versionFile   = ".hermes-version"

	checkInterval = 10 * time.Minute
	checkTimeout  = 15 * time.Second
	stallTimeout  = time.Minute

	maxCatalogBytes = 8 << 30
	maxListBytes    = 16 << 20
	maxListFiles    = 20000
)

// Database describes one optional database. Versions start with
// their date, so a later version compares greater.
type Database struct {
	ID        string `json:"id"`
	Installed string `json:"installed"`
	Available string `json:"available"`
	Update    bool   `json:"update"`
}

// Status describes installed databases and a running download.
type Status struct {
	Databases  []Database `json:"databases"`
	Working    bool       `json:"working"`
	Current    string     `json:"current"`
	Done       int64      `json:"done"`
	Total      int64      `json:"total"`
	Error      string     `json:"error"`
	CheckError string     `json:"checkError"`
}

type manifest struct {
	Version string `json:"version"`
	Size    int64  `json:"size"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

// Manager downloads databases next to the installed ones and asks
// Hermes to restart with them.
type Manager struct {
	ctx         context.Context
	catalogPath string
	listsPath   string
	restart     func()

	client                          *http.Client
	catalogURL, listsURL, commitURL string

	mu        sync.Mutex
	status    Status
	catalog   manifest
	lists     string
	commit    string
	checkedAt time.Time
}

// New prepares downloads that stop with ctx.
func New(ctx context.Context, catalogPath, listsPath string, restart func()) *Manager {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second

	return &Manager{
		ctx: ctx, catalogPath: catalogPath, listsPath: listsPath, restart: restart,
		client:     &http.Client{Transport: transport},
		catalogURL: catalogURL, listsURL: listsURL, commitURL: commitURL,
	}
}

// Activate puts a downloaded catalog in place. Must run before the
// catalog is opened.
func Activate(catalogPath string) error {
	err := os.Rename(catalogPath+pendingSuffix, catalogPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}

// Status looks for new versions at most every ten minutes.
func (m *Manager) Status(ctx context.Context) Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.status.Working && time.Since(m.checkedAt) > checkInterval {
		m.check(ctx)
	}

	status := m.status
	status.Databases = []Database{
		database("catalog", catalogVersion(m.catalogPath), m.catalog.Version),
		database("lists", listsVersion(m.listsPath), m.lists),
	}

	return status
}

func database(id, installed, available string) Database {
	return Database{
		ID: id, Installed: installed, Available: available,
		Update: available > installed,
	}
}

func catalogVersion(path string) string {
	provider, err := offline.Open(path)
	if err != nil {
		return ""
	}
	defer provider.Close()

	return provider.Version
}

// listsVersion is "0" for lists that were installed by hand.
func listsVersion(path string) string {
	version, err := os.ReadFile(filepath.Join(path, versionFile))
	if err == nil {
		return strings.TrimSpace(string(version))
	}

	if entries, err := os.ReadDir(path); err == nil && len(entries) > 0 {
		return "0"
	}

	return ""
}

func (m *Manager) check(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	var commit struct {
		SHA    string `json:"sha"`
		Commit struct {
			Committer struct {
				Date string `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}

	var available manifest

	catalogErr := m.getJSON(ctx, m.catalogURL+"catalog.json", &available)
	if catalogErr == nil {
		m.catalog = available
	}

	listsErr := m.getJSON(ctx, m.commitURL, &commit)
	if listsErr == nil && len(commit.Commit.Committer.Date) >= 10 && len(commit.SHA) >= 7 {
		m.commit = commit.SHA
		m.lists = commit.Commit.Committer.Date[:10] + " " + commit.SHA[:7]
	}

	m.checkedAt = time.Now()
	m.status.CheckError = ""

	if err := errors.Join(catalogErr, listsErr); err != nil {
		log.Printf("Check for new databases: %v", err)
		m.status.CheckError = "Unable to look for new versions. Check the internet connection of the server."

		// Try again soon.
		m.checkedAt = m.checkedAt.Add(time.Minute - checkInterval)
	}
}

func (m *Manager) getJSON(ctx context.Context, address string, target any) error {
	body, _, err := m.get(ctx, address)
	if err != nil {
		return err
	}
	defer body.Close()

	return json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(target)
}

func (m *Manager) get(ctx context.Context, address string) (io.ReadCloser, int64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, 0, err
	}

	request.Header.Set("User-Agent", "Hermes")

	// Without a token GitHub allows 60 API requests an hour per address.
	if token := os.Getenv("HERMES_GITHUB_TOKEN"); token != "" && strings.HasPrefix(address, "https://api.github.com/") {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := m.client.Do(request)
	if err != nil {
		return nil, 0, err
	}

	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, 0, fmt.Errorf("%s: %s", address, response.Status)
	}

	return response.Body, response.ContentLength, nil
}

// Update downloads all missing and outdated databases in the
// background. It reports whether there was something to do.
func (m *Manager) Update(ctx context.Context) bool {
	pending := make(map[string]bool)
	for _, item := range m.Status(ctx).Databases {
		pending[item.ID] = item.Update
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.status.Working {
		return true
	}

	if !pending["catalog"] && !pending["lists"] {
		return false
	}

	m.status = Status{Working: true}

	go m.update(pending, m.catalog, m.lists, m.commit)

	return true
}

func (m *Manager) update(pending map[string]bool, catalog manifest, lists, commit string) {
	var err error

	installed := false

	// The small lists come first and stay even if the catalog fails.
	if pending["lists"] {
		if err = m.installLists(lists, commit); err == nil {
			installed = true
			log.Printf("Reading lists %s installed", lists)
		}
	}

	if pending["catalog"] {
		catalogErr := m.installCatalog(catalog)
		err = errors.Join(err, catalogErr)

		if catalogErr == nil {
			installed = true
			log.Printf("Comic catalog %s downloaded", catalog.Version)
		}
	}

	m.mu.Lock()
	m.status = Status{}

	if err != nil && m.ctx.Err() == nil {
		log.Printf("Database download: %v", err)
		m.status.Error = "The download failed: " + err.Error()
	}
	m.mu.Unlock()

	if installed && m.ctx.Err() == nil {
		m.restart()
	}
}

// progress counts bytes and cancels a download that stalls.
type progress struct {
	io.Reader
	manager *Manager
	stalled *time.Timer
}

func (p *progress) Read(buffer []byte) (int, error) {
	n, err := p.Reader.Read(buffer)
	p.stalled.Reset(stallTimeout)

	p.manager.mu.Lock()
	p.manager.status.Done += int64(n)
	p.manager.mu.Unlock()

	return n, err
}

func (m *Manager) download(name, address string, use func(io.Reader) error) error {
	ctx, cancel := context.WithCancelCause(m.ctx)
	defer cancel(nil)

	stalled := time.AfterFunc(stallTimeout, func() {
		cancel(errors.New("no data received for a minute"))
	})
	defer stalled.Stop()

	body, length, err := m.get(ctx, address)
	if err != nil {
		return err
	}
	defer body.Close()

	m.mu.Lock()
	m.status.Current, m.status.Done, m.status.Total = name, 0, max(length, 0)
	m.mu.Unlock()

	err = use(&progress{Reader: body, manager: m, stalled: stalled})
	if cause := context.Cause(ctx); err != nil && cause != nil {
		return cause
	}

	return err
}

func (m *Manager) installCatalog(expected manifest) error {
	if expected.Bytes < 1 || expected.Bytes > maxCatalogBytes {
		return fmt.Errorf("invalid catalog size")
	}

	part := m.catalogPath + ".part"
	defer os.Remove(part)

	err := m.download("catalog", m.catalogURL+"hermes-metadata.db.gz", func(source io.Reader) error {
		if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
			return err
		}

		file, err := os.Create(part)
		if err != nil {
			return err
		}
		defer file.Close()

		hash := sha256.New()
		source = io.TeeReader(source, hash)

		unpacked, err := gzip.NewReader(source)
		if err != nil {
			return err
		}

		size, err := io.Copy(file, io.LimitReader(unpacked, expected.Bytes+1))
		if err != nil {
			return err
		}

		// Read the remaining bytes for the checksum.
		if _, err := io.Copy(io.Discard, source); err != nil {
			return err
		}

		if size != expected.Bytes || hex.EncodeToString(hash.Sum(nil)) != expected.SHA256 {
			return fmt.Errorf("the comic catalog arrived damaged")
		}

		return errors.Join(file.Sync(), file.Close())
	})

	if err != nil {
		return err
	}

	if version := catalogVersion(part); version != expected.Version {
		return fmt.Errorf("unexpected catalog version %q", version)
	}

	// The running catalog is replaced at the next start.
	return os.Rename(part, m.catalogPath+pendingSuffix)
}

func (m *Manager) installLists(version, commit string) error {
	target := m.listsPath + pendingSuffix
	previous := m.listsPath + ".old"

	if err := errors.Join(os.RemoveAll(target), os.RemoveAll(previous)); err != nil {
		return err
	}
	defer os.RemoveAll(target)

	if err := m.download("lists", m.listsURL+commit, func(source io.Reader) error {
		return unpackLists(source, target)
	}); err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(target, versionFile), []byte(version), 0o644); err != nil {
		return err
	}

	if err := os.Rename(m.listsPath, previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.Rename(target, m.listsPath); err != nil {
		return errors.Join(err, os.Rename(previous, m.listsPath))
	}

	return os.RemoveAll(previous)
}

// unpackLists extracts only reading lists, without the top folder.
func unpackLists(source io.Reader, target string) error {
	unpacked, err := gzip.NewReader(source)
	if err != nil {
		return err
	}

	archive := tar.NewReader(unpacked)
	count := 0

	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return err
		}

		_, name, _ := strings.Cut(header.Name, "/")

		if header.Typeflag != tar.TypeReg || !strings.HasSuffix(strings.ToLower(name), ".cbl") {
			continue
		}

		name = filepath.FromSlash(name)

		if count++; count > maxListFiles || header.Size > maxListBytes || !filepath.IsLocal(name) {
			return fmt.Errorf("unexpected reading list archive")
		}

		data, err := io.ReadAll(archive)
		if err != nil {
			return err
		}

		file := filepath.Join(target, name)

		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}

		if err := os.WriteFile(file, data, 0o644); err != nil {
			return err
		}
	}

	if count == 0 {
		return fmt.Errorf("the archive contains no reading lists")
	}

	return nil
}
