#!/usr/bin/env python3
"""Build the offline metadata file for Hermes from a Grand Comics Database dump.

Hermes needs this file for the multiverse pages, for recognising collected
editions and for cover recognition, but ships neither the file nor a tool to create it. The layout was
derived from the queries in Hermes v0.6.0 (backend/internal/offline).

    python gcd-to-hermes.py current.zip hermes-metadata.db

Get the SQLite dump (free account) from https://www.comics.org/download/.
The data is licensed CC BY-SA 4.0 by the Grand Comics Database. Needs only
Python 3.9+ and about 10 GB of free disk space while it runs.
"""
import argparse
import os
import re
import shutil
import sqlite3
import sys
import tempfile
import time
import zipfile
from pathlib import Path

# GCD multiverse id -> franchise name used by Hermes (it knows only these two).
FRANCHISES = {1: "dc", 2: "marvel"}
# GCD keeps the main universes without a designation; Hermes looks up its
# Marvel texts, artwork and timeline by "Earth-616".
MAIN = {1: ("Main universe", ""), 2: ("Main universe", "Earth-616")}

SCHEMA = """
CREATE TABLE metadata_info (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE publishers (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE series (
    id INTEGER PRIMARY KEY, name TEXT NOT NULL, publisher_id INTEGER,
    year_began INTEGER, year_began_uncertain INTEGER NOT NULL,
    language_id INTEGER, publishing_format TEXT NOT NULL);
CREATE TABLE issues (
    id INTEGER PRIMARY KEY, series_id INTEGER NOT NULL, number TEXT NOT NULL,
    title TEXT NOT NULL, key_date TEXT NOT NULL, valid_isbn TEXT NOT NULL,
    variant_of_id INTEGER, sort_code INTEGER);
CREATE TABLE story_types (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE stories (
    id INTEGER PRIMARY KEY, issue_id INTEGER NOT NULL, type_id INTEGER,
    page_count NUMERIC, page_count_uncertain INTEGER NOT NULL);
CREATE TABLE reprints (
    id INTEGER PRIMARY KEY, origin_id INTEGER, target_id INTEGER,
    origin_issue_id INTEGER, target_issue_id INTEGER, notes TEXT NOT NULL);
CREATE TABLE reality_catalog (
    id INTEGER PRIMARY KEY, franchise TEXT NOT NULL, name TEXT NOT NULL,
    designation TEXT NOT NULL, publication_year INTEGER,
    publication_year_uncertain INTEGER NOT NULL);
CREATE TABLE reality_issues (
    reality_id INTEGER NOT NULL, issue_id INTEGER NOT NULL,
    series_id INTEGER NOT NULL, series_name TEXT NOT NULL,
    issue_number TEXT NOT NULL, series_start_year INTEGER,
    publisher TEXT NOT NULL, publication_date TEXT NOT NULL,
    PRIMARY KEY (reality_id, issue_id)) WITHOUT ROWID;
"""

COPY = [
    ("Series", """
INSERT INTO series
SELECT s.id, s.name, s.publisher_id, s.year_began, COALESCE(s.year_began_uncertain, 0),
       s.language_id,
       CASE WHEN lower(trim(s.publishing_format)) IN ('collected edition', 'collected editions')
            THEN 'collected edition' ELSE COALESCE(s.publishing_format, '') END
FROM gcd.gcd_series s
WHERE s.deleted = 0 AND s.language_id IN (SELECT id FROM languages)"""),
    ("Publishers", """
INSERT INTO publishers
SELECT id, name FROM gcd.gcd_publisher
WHERE id IN (SELECT publisher_id FROM series)"""),
    ("Issues", """
INSERT INTO issues
SELECT i.id, i.series_id, COALESCE(i.number, ''), COALESCE(i.title, ''),
       COALESCE(i.key_date, ''), COALESCE(i.valid_isbn, ''), i.variant_of_id, i.sort_code
FROM gcd.gcd_issue i JOIN series s ON s.id = i.series_id
WHERE i.deleted = 0"""),
    ("Story types", "INSERT INTO story_types SELECT id, name FROM gcd.gcd_story_type"),
    ("Reprints", """
INSERT INTO reprints
SELECT r.id, r.origin_id, r.target_id, r.origin_issue_id, r.target_issue_id,
       COALESCE(r.notes, '')
FROM gcd.gcd_reprint r
JOIN issues o ON o.id = r.origin_issue_id
JOIN issues t ON t.id = r.target_issue_id"""),
    # Hermes reads stories only to follow reprints.
    ("Stories", """
INSERT INTO stories
SELECT s.id, s.issue_id, s.type_id, s.page_count, COALESCE(s.page_count_uncertain, 0)
FROM gcd.gcd_story s
WHERE s.deleted = 0 AND s.issue_id IN (
    SELECT origin_issue_id FROM reprints UNION SELECT target_issue_id FROM reprints)"""),
    ("Realities", """
INSERT INTO reality_catalog
SELECT u.id, f.franchise,
       COALESCE(m.name, NULLIF(trim(u.name), ''), NULLIF(trim(u.designation), ''), 'Unnamed'),
       COALESCE(m.designation, trim(u.designation), ''),
       u.year_first_published, COALESCE(u.year_first_published_uncertain, 0)
FROM gcd.gcd_universe u
JOIN franchises f ON f.verse_id = u.verse_id
LEFT JOIN main_names m ON m.id = u.id
WHERE u.deleted = 0"""),
    # Original comics only: at least one comic story (type 19) set in that
    # reality, no variant covers and no collected editions.
    ("Comics per reality", """
INSERT OR IGNORE INTO reality_issues
SELECT r.id, i.id, s.id, s.name, i.number, s.year_began, COALESCE(p.name, ''), i.key_date
FROM gcd.gcd_story_universe su
JOIN reality_catalog r ON r.id = su.universe_id
JOIN gcd.gcd_story st ON st.id = su.story_id AND st.deleted = 0 AND st.type_id = 19
JOIN issues i ON i.id = st.issue_id AND i.variant_of_id IS NULL
JOIN series s ON s.id = i.series_id AND lower(s.publishing_format) NOT LIKE '%collected%'
LEFT JOIN publishers p ON p.id = s.publisher_id"""),
]

INDEXES = """
CREATE INDEX series_name ON series (name COLLATE NOCASE, year_began);
CREATE INDEX issues_series ON issues (series_id, sort_code);
CREATE INDEX stories_issue ON stories (issue_id, type_id);
CREATE INDEX reprints_target ON reprints (target_id);
CREATE INDEX reprints_target_issue ON reprints (target_issue_id);
CREATE INDEX reality_issues_issue ON reality_issues (issue_id);
ANALYZE;
"""


def uri(path):
    return Path(path).resolve().as_uri() + "?mode=ro"


def snapshot_date(name):
    match = re.search(r"\d{4}-\d{2}-\d{2}", name)
    return match.group() if match else time.strftime("%Y-%m-%d")


def unpack(archive, folder):
    with zipfile.ZipFile(archive) as z:
        files = [i for i in z.infolist() if i.filename.lower().endswith((".db", ".sqlite", ".sqlite3"))]
        if len(files) != 1:
            sys.exit("The zip file contains no SQLite dump. Choose the SQLite download at GCD.")
        if shutil.disk_usage(folder).free < files[0].file_size * 1.3:
            sys.exit(f"Not enough free disk space: {files[0].file_size * 1.3 / 1e9:.0f} GB needed.")
        target = Path(folder, "dump.db")
        print(f"Unpacking {files[0].filename} ({files[0].file_size / 1e9:.1f} GB) ...", flush=True)
        with z.open(files[0]) as src, open(target, "wb") as dst:
            shutil.copyfileobj(src, dst, 1 << 24)
        return target, snapshot_date(files[0].filename)


def remove(folder):
    # On Windows a virus scanner may still hold the freshly unpacked file.
    for _ in range(30):
        shutil.rmtree(folder, ignore_errors=True)
        if not os.path.exists(folder):
            return
        time.sleep(2)
    print(f"Please delete this folder yourself: {folder}")


def build(dump, date, output, languages):
    part = output.with_name(output.name + ".part")
    part.unlink(missing_ok=True)
    db = sqlite3.connect(part.resolve().as_uri(), uri=True)
    try:
        db.executescript("PRAGMA journal_mode=OFF; PRAGMA synchronous=OFF; PRAGMA cache_size=-500000;")
        db.execute("ATTACH ? AS gcd", (uri(dump),))
        tables = {r[0] for r in db.execute("SELECT name FROM gcd.sqlite_master WHERE type = 'table'")}
        missing = {"gcd_universe", "gcd_story_universe", "gcd_issue", "gcd_reprint"} - tables
        if missing:
            sys.exit(f"Not a current GCD dump, missing: {', '.join(sorted(missing))}")
        db.executescript(SCHEMA)
        db.execute("CREATE TEMP TABLE languages (id INTEGER PRIMARY KEY)")
        for code in languages:
            row = db.execute("SELECT id FROM gcd.stddata_language WHERE code = ?", (code,)).fetchone()
            if not row:
                sys.exit(f"Unknown language code: {code}")
            db.execute("INSERT OR IGNORE INTO languages VALUES (?)", row)
        db.execute("CREATE TEMP TABLE franchises (verse_id INTEGER PRIMARY KEY, franchise TEXT)")
        db.executemany("INSERT INTO franchises VALUES (?, ?)", FRANCHISES.items())
        db.execute("CREATE TEMP TABLE main_names (id INTEGER PRIMARY KEY, name TEXT, designation TEXT)")
        for verse, names in MAIN.items():
            db.execute("INSERT INTO main_names SELECT mainstream_id, ?, ? FROM gcd.gcd_multiverse WHERE id = ?",
                       (*names, verse))
        for label, sql in COPY:
            print(f"{label:20}{db.execute(sql).rowcount:>10,}", flush=True)
        db.executemany("INSERT INTO metadata_info VALUES (?, ?)", [
            ("schema_version", "1"),
            ("reality_catalog_version", "1"),
            ("source", "Grand Comics Database"),
            ("snapshot_date", date),
            ("license", "CC BY-SA 4.0, https://www.comics.org/, converted for Hermes"),
        ])
        db.commit()
        db.execute("DETACH gcd")
        print("Creating indexes ...", flush=True)
        db.executescript(INDEXES)
        for franchise in FRANCHISES.values():
            if not db.execute("SELECT 1 FROM reality_issues i JOIN reality_catalog r ON r.id = i.reality_id "
                              "WHERE r.franchise = ? LIMIT 1", (franchise,)).fetchone():
                sys.exit(f"No comics found for {franchise}; the dump layout may have changed.")
        if db.execute("PRAGMA main.quick_check").fetchone()[0] != "ok":
            sys.exit("The new file is damaged, please run again.")
    except BaseException:
        db.close()
        part.unlink(missing_ok=True)
        raise
    db.close()
    os.replace(part, output)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("dump", type=Path, help="current.zip from GCD or the unpacked .db file")
    parser.add_argument("output", type=Path, nargs="?", default=Path("hermes-metadata.db"))
    parser.add_argument("--languages", default="en,de", help="comma-separated language codes, default: en,de")
    args = parser.parse_args()
    if not args.dump.is_file():
        sys.exit(f"File not found: {args.dump}")
    if args.output.resolve() == args.dump.resolve():
        sys.exit("Output and dump must be different files.")
    languages = [c.strip() for c in args.languages.split(",") if c.strip()]
    started = time.time()
    if zipfile.is_zipfile(args.dump):
        folder = tempfile.mkdtemp(prefix="gcd-", dir=args.output.resolve().parent)
        try:
            dump, date = unpack(args.dump, folder)
            build(dump, date, args.output, languages)
        finally:
            remove(folder)
    else:
        build(args.dump, snapshot_date(args.dump.name), args.output, languages)
    print(f"Done: {args.output} ({args.output.stat().st_size / 1e6:.0f} MB, "
          f"{time.time() - started:.0f} s)")


if __name__ == "__main__":
    main()
