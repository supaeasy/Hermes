package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
)

var ErrAnalysisLimit = errors.New("analysis queue or payload limit")

func migrateOmnibusAnalysis(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS omnibus_analysis_jobs (
 book_id TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
 fingerprint TEXT NOT NULL,
 version TEXT NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('pending','running','complete','failed')),
 checkpoint TEXT NOT NULL DEFAULT '{}' CHECK(length(checkpoint)<=4194304),
 proposals TEXT NOT NULL DEFAULT '{}' CHECK(length(proposals)<=262144),
 attempts INTEGER NOT NULL DEFAULT 0,
 retry_at INTEGER NOT NULL DEFAULT 0,
 updated_at INTEGER NOT NULL DEFAULT (unixepoch())
 ); CREATE INDEX IF NOT EXISTS idx_omnibus_jobs_ready ON omnibus_analysis_jobs(status,retry_at,updated_at);
 CREATE TABLE IF NOT EXISTS omnibus_analysis_leases(book_id TEXT PRIMARY KEY REFERENCES omnibus_analysis_jobs(book_id) ON DELETE CASCADE,token TEXT NOT NULL);`)
	return err
}

type OmnibusAnalysisJob struct {
	Lease       string          `json:"-"`
	BookID      string          `json:"-"`
	Fingerprint string          `json:"-"`
	Version     string          `json:"version"`
	Status      string          `json:"status"`
	Checkpoint  json.RawMessage `json:"-"`
	Proposals   json.RawMessage `json:"proposals"`
	Attempts    int             `json:"attempts"`
}

func ScheduleOmnibusAnalysis(ctx context.Context, db *sql.DB, book, fingerprint, version string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var eligible int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM books b JOIN libraries l ON l.id=b.library_id WHERE b.id=? AND b.available=1 AND l.type IN ('comics', 'mixed') AND lower(b.format) IN ('cbz','cbr','pdf')`, book).Scan(&eligible); err != nil {
		return err
	}
	if eligible != 1 {
		return sql.ErrNoRows
	}
	var same int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM omnibus_analysis_jobs WHERE book_id=? AND fingerprint=? AND version=? AND status IN ('pending','running','complete')`, book, fingerprint, version).Scan(&same); err != nil {
		return err
	}
	if same > 0 {
		return tx.Commit()
	}
	var queued int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM omnibus_analysis_jobs WHERE status IN ('pending','running')`).Scan(&queued); err != nil {
		return err
	}
	if queued >= 2000 {
		return ErrAnalysisLimit
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO omnibus_analysis_jobs(book_id,fingerprint,version,status) VALUES(?,?,?,'pending') ON CONFLICT(book_id) DO UPDATE SET fingerprint=excluded.fingerprint,version=excluded.version,status='pending',checkpoint='{}',proposals='{}',attempts=0,retry_at=0,updated_at=unixepoch()`, book, fingerprint, version)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func GetOmnibusAnalysis(ctx context.Context, db *sql.DB, book string) (OmnibusAnalysisJob, error) {
	var job OmnibusAnalysisJob
	var checkpoint, proposals string
	err := db.QueryRowContext(ctx, `SELECT book_id,fingerprint,version,status,checkpoint,proposals,attempts FROM omnibus_analysis_jobs WHERE book_id=?`, book).Scan(&job.BookID, &job.Fingerprint, &job.Version, &job.Status, &checkpoint, &proposals, &job.Attempts)
	job.Checkpoint = json.RawMessage(checkpoint)
	job.Proposals = json.RawMessage(proposals)
	return job, err
}

func ClaimOmnibusAnalysis(ctx context.Context, db *sql.DB) (OmnibusAnalysisJob, error) {
	var job OmnibusAnalysisJob
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return job, err
	}
	defer tx.Rollback()
	// A dead worker's lease is recovered without deleting its checkpoint.
	if _, err = tx.ExecContext(ctx, `UPDATE omnibus_analysis_jobs SET status='pending' WHERE status='running' AND updated_at<unixepoch()-300`); err != nil {
		return job, err
	}
	var checkpoint string
	err = tx.QueryRowContext(ctx, `SELECT j.book_id,j.fingerprint,j.version,j.checkpoint,j.attempts FROM omnibus_analysis_jobs j JOIN books b ON b.id=j.book_id JOIN libraries l ON l.id=b.library_id WHERE j.status='pending' AND j.retry_at<=unixepoch() AND b.available=1 AND l.type IN ('comics', 'mixed') ORDER BY CASE WHEN j.checkpoint <> '{}' THEN 0 ELSE 1 END,j.updated_at,j.book_id LIMIT 1`).Scan(&job.BookID, &job.Fingerprint, &job.Version, &checkpoint, &job.Attempts)
	if err != nil {
		return job, err
	}
	job.Checkpoint = json.RawMessage(checkpoint)
	job.Status = "running"
	var token [16]byte
	if _, err = rand.Read(token[:]); err != nil {
		return job, err
	}
	job.Lease = hex.EncodeToString(token[:])
	if _, err = tx.ExecContext(ctx, `INSERT INTO omnibus_analysis_leases(book_id,token) VALUES(?,?) ON CONFLICT(book_id) DO UPDATE SET token=excluded.token`, job.BookID, job.Lease); err != nil {
		return job, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE omnibus_analysis_jobs SET status='running',updated_at=unixepoch() WHERE book_id=? AND fingerprint=?`, job.BookID, job.Fingerprint)
	if err != nil {
		return job, err
	}
	return job, tx.Commit()
}

func PublishOmnibusAnalysis(ctx context.Context, db *sql.DB, job OmnibusAnalysisJob, status string, checkpoint, proposals []byte) error {
	if len(checkpoint) > 4194304 || len(proposals) > 262144 || !json.Valid(checkpoint) || !json.Valid(proposals) {
		return ErrAnalysisLimit
	}
	if status != "pending" && status != "complete" && status != "failed" {
		return ErrAnalysisLimit
	}
	_, err := db.ExecContext(ctx, `UPDATE omnibus_analysis_jobs SET status=?,checkpoint=?,proposals=?,attempts=attempts+?,retry_at=unixepoch()+?,updated_at=unixepoch() WHERE book_id=? AND fingerprint=? AND version=? AND status='running' AND EXISTS(SELECT 1 FROM omnibus_analysis_leases WHERE book_id=? AND token=?)`, status, string(checkpoint), string(proposals), status == "failed", 2, job.BookID, job.Fingerprint, job.Version, job.BookID, job.Lease)
	return err
}
