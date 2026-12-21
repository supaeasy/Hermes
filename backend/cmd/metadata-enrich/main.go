package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// openPreviewDatabase opens an existing library without
// running migrations or making persistent changes.
func openPreviewDatabase(path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	normalized := filepath.ToSlash(absolute)

	if !strings.HasPrefix(normalized, "/") {
		normalized = "/" + normalized
	}

	uri := url.URL{
		Scheme:   "file",
		Path:     normalized,
		RawQuery: "mode=ro&_pragma=query_only(1)",
	}

	db, err := sql.Open("sqlite", uri.String())

	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

// main runs explicit offline collected-edition enrichment.
// Preview mode never modifies the library database.
func main() {
	libraryPath := flag.String(
		"library", "", "Existing Hermes library database",
	)

	metadataPath := flag.String(
		"metadata", "", "Offline metadata database",
	)

	apply := flag.Bool(
		"apply", false, "Persist eligible associations",
	)

	flag.Parse()

	if *libraryPath == "" || *metadataPath == "" {
		log.Fatal("Both -library and -metadata are required")
	}

	for _, path := range []string{
		*libraryPath, *metadataPath,
	} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			log.Fatalf("Invalid database: %s", path)
		}
	}

	// Applying enrichment remains disabled until source
	// classification and integration tests are complete.
	if *apply {
		absolute, err := filepath.Abs(*libraryPath)
		if err != nil {
			log.Fatal(err)
		}

		resolved, err := filepath.EvalSymlinks(absolute)
		if err != nil {
			log.Fatal(err)
		}

		if filepath.ToSlash(resolved) !=
			"/volume1/Hermes/dev/data/enrichment-validation.db" {
			log.Fatal("Apply requires isolated development validation database")
		}

		libraryInfo, err := os.Stat(resolved)
		if err != nil {
			log.Fatal(err)
		}

		for _, protected := range []string{
			"/volume1/Hermes/data/hermes.db",
			"/volume1/Hermes/dev/data/hermes.db",
		} {
			info, err := os.Stat(protected)
			if err != nil {
				log.Fatal(err)
			}

			if os.SameFile(libraryInfo, info) {
				log.Fatal("Protected library database")
			}
		}
	}

	var db *sql.DB
	var err error

	if *apply {
		db, err = database.Open(*libraryPath)
	} else {
		db, err = openPreviewDatabase(*libraryPath)
	}
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	provider, err := offline.Open(*metadataPath)
	if err != nil {
		log.Fatal(err)
	}

	defer provider.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 5*time.Minute,
	)

	defer cancel()

	started := time.Now()

	rows, err := db.QueryContext(ctx, `
SELECT b.id
FROM books b
JOIN book_metadata m ON m.book_id = b.id
WHERE b.available = 1
  AND b.modified = m.source_modified
  AND b.size = m.source_size
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND trim(COALESCE(m.series, '')) <> ''
  AND instr(lower(m.series), 'omnibus') > 0
ORDER BY b.id
`)

	if err != nil {
		log.Fatal(err)
	}

	ids := make([]string, 0)

	for rows.Next() {
		var id string

		if err := rows.Scan(&id); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}

	rows.Close()

	fmt.Printf("Metadata snapshot: %s\n", provider.Snapshot)
	fmt.Printf("Omnibus candidates: %d\n", len(ids))
	if *apply {
		fmt.Println("Mode: ISOLATED VALIDATION APPLY")
	} else {
		fmt.Println("Mode: READ-ONLY PREVIEW")
	}

	counts := make(map[string]int)
	totalIssues := 0
	failures := 0

	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			log.Fatal(err)
		}

		result, err := provider.EnrichCollectedEdition(
			ctx, db, id, *apply,
		)

		if err != nil {
			failures++

			fmt.Printf(
				"ERROR | %s | %v\n", id, err,
			)

			continue
		}

		counts[result.Status]++

		// Report local identity and catalog candidates
		// without relaxing automatic matching safeguards.
		if !*apply && result.Status != "preview" {
			metadata, metadataErr := database.GetBookMetadata(db, id)

			if metadataErr == nil {
				fmt.Println("=== EDITION CONFLICT ===")
				fmt.Printf(
					"Local: %q | Publisher: %q | Number: %q | Year: %v\n",
					metadata.Series,
					metadata.Publisher,
					metadata.Number,
					formatPreviewYear(metadata.Year),
				)

				candidates, candidateErr :=
					provider.FindCollectedEditions(
						ctx, metadata.Series, 200,
					)

				if candidateErr != nil {
					fmt.Printf("Lookup error: %v\n", candidateErr)
				} else {
					for _, candidate := range candidates {
						if candidate.VariantOfID != nil {
							continue
						}

						fmt.Printf(
							"Candidate: GCD %d | %q | #%s | %s\n",
							candidate.ID,
							candidate.Series,
							candidate.Number,
							candidate.Date,
						)
					}
				}
			}
		}

		if result.Status == "preview" || result.Status == "saved" {
			totalIssues += result.WholeIssues
		}

		fmt.Printf(
			"%s | %s | GCD %d | %d issues | %s\n",
			strings.ToUpper(result.Status),
			result.Series,
			result.EditionID,
			result.WholeIssues,
			result.Reason,
		)
	}

	keys := make([]string, 0, len(counts))

	for key := range counts {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	fmt.Println("\n=== SUMMARY ===")

	for _, key := range keys {
		fmt.Printf("%s: %d\n", key, counts[key])
	}

	fmt.Printf("Eligible issue associations: %d\n", totalIssues)
	fmt.Printf("Errors: %d\n", failures)
	fmt.Printf("Elapsed: %s\n", time.Since(started))

	if failures > 0 {
		log.Fatal("Preview completed with errors")
	}

	if *apply {
		catalog, err := database.ReconcileCatalogMatches(db)
		if err != nil {
			log.Fatal(err)
		}

		chronology, err := database.ReconcileChronologyMatches(db)
		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("\n=== RECONCILIATION RESULTS ===")
		fmt.Printf("Catalog matched: %d\n", catalog.Matched)
		fmt.Printf("Catalog missing: %d\n", catalog.Missing)
		fmt.Printf("Catalog ambiguous: %d\n", catalog.Ambiguous)
		fmt.Printf("Catalog uncertain: %d\n", catalog.Uncertain)
		fmt.Printf("Chronology placements checked: %d\n", chronology)

		fmt.Println("VALIDATION APPLY COMPLETE")
	} else {
		fmt.Println("PREVIEW COMPLETE - NO DATABASE CHANGES")
	}
}

// Ensure the existing library database driver is registered.
var _ = database.GetBookMetadata

// formatPreviewYear displays optional publication years
// without printing their pointer addresses.
func formatPreviewYear(year *int) string {
	if year == nil {
		return "unknown"
	}

	return fmt.Sprint(*year)
}
