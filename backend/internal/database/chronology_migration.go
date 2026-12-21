package database

import "database/sql"

// migrateChronology initializes fictional chronology storage
// independently of publication dates and local archive identity.
//
// No fictional dates or story relationships are invented.
func migrateChronology(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = tx.Exec(`
CREATE TABLE IF NOT EXISTS reality_discovery_attempts (
    identity_key TEXT PRIMARY KEY,
    catalog_snapshot TEXT NOT NULL,
    rule_version INTEGER NOT NULL,
    status TEXT NOT NULL,
    checked_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS universe_continuities (
    id TEXT PRIMARY KEY,
    universe_id TEXT NOT NULL,
    name TEXT NOT NULL COLLATE NOCASE,
    description TEXT NOT NULL DEFAULT '',
    calendar TEXT NOT NULL DEFAULT 'relative'
        CHECK(calendar IN (
            'relative',
            'bby_aby',
            'gregorian',
            'custom'
        )),
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch()),

    CHECK(length(trim(name)) BETWEEN 1 AND 200),
    UNIQUE(universe_id, name),

    FOREIGN KEY(universe_id)
        REFERENCES comic_universes(id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_continuities_universe
ON universe_continuities(universe_id);

CREATE TABLE IF NOT EXISTS continuity_eras (
    id TEXT PRIMARY KEY,
    continuity_id TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL,
    start_year INTEGER,
    end_year INTEGER,
    source_reference TEXT NOT NULL DEFAULT '',

    CHECK(length(trim(name)) BETWEEN 1 AND 200),
    CHECK(
        start_year IS NULL OR
        end_year IS NULL OR
        start_year <= end_year
    ),

    UNIQUE(continuity_id, name),
    UNIQUE(id, continuity_id),

    FOREIGN KEY(continuity_id)
        REFERENCES universe_continuities(id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_continuity_eras_order
ON continuity_eras(continuity_id, sort_order);

CREATE TABLE IF NOT EXISTS chronology_sources (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    reference TEXT NOT NULL DEFAULT '',
    version TEXT NOT NULL DEFAULT '',
    source_kind TEXT NOT NULL
        CHECK(source_kind IN (
            'official',
            'curated',
            'metadata',
            'manual'
        )),
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),

    CHECK(length(trim(name)) BETWEEN 1 AND 200)
);

CREATE TABLE IF NOT EXISTS chronology_placements (
    id TEXT PRIMARY KEY,
    continuity_id TEXT NOT NULL,
    era_id TEXT,
    source_id TEXT NOT NULL,

    -- Local ownership is optional. Missing comics remain
    -- part of their documented fictional chronology.
    book_id TEXT,

    title TEXT NOT NULL,
    series_name TEXT NOT NULL DEFAULT '',
    issue_number TEXT NOT NULL DEFAULT '',
    publisher TEXT NOT NULL DEFAULT '',
    series_start_year INTEGER,
    run_volume INTEGER,
    publication_year INTEGER,
    number_kind TEXT NOT NULL DEFAULT '',

    fictional_start_year INTEGER,
    fictional_end_year INTEGER,
    date_label TEXT NOT NULL DEFAULT '',
    relative_order INTEGER,

    precision TEXT NOT NULL DEFAULT 'unknown'
        CHECK(precision IN (
            'exact',
            'approximate',
            'range',
            'era',
            'relative',
            'unknown'
        )),

    confidence TEXT NOT NULL DEFAULT 'unverified'
        CHECK(confidence IN (
            'verified',
            'supported',
            'uncertain',
            'unverified'
        )),

    source_item_key TEXT NOT NULL,
    source_reference TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',

    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch()),

    CHECK(length(trim(title)) BETWEEN 1 AND 500),

    CHECK(
        fictional_start_year IS NULL OR
        fictional_end_year IS NULL OR
        fictional_start_year <= fictional_end_year
    ),

    CHECK(
        publication_year IS NULL OR
        publication_year BETWEEN 1 AND 9999
    ),

    CHECK(
        series_start_year IS NULL OR
        series_start_year BETWEEN 1 AND 9999
    ),

    CHECK(
        run_volume IS NULL OR run_volume > 0
    ),

    CHECK(
        precision != 'exact' OR (
            fictional_start_year IS NOT NULL
            AND (
                fictional_end_year IS NULL OR
                fictional_end_year = fictional_start_year
            )
        )
    ),

    CHECK(
        precision != 'approximate' OR
        fictional_start_year IS NOT NULL
    ),

    CHECK(
        precision != 'range' OR (
            fictional_start_year IS NOT NULL
            AND fictional_end_year IS NOT NULL
        )
    ),

    CHECK(
        precision != 'era' OR era_id IS NOT NULL
    ),

    CHECK(
        precision != 'relative' OR
        relative_order IS NOT NULL
    ),

    CHECK(length(trim(source_item_key)) > 0),

    UNIQUE(
        continuity_id,
        source_id,
        source_item_key
    ),

    FOREIGN KEY(continuity_id)
        REFERENCES universe_continuities(id)
        ON DELETE CASCADE,

    FOREIGN KEY(era_id, continuity_id)
        REFERENCES continuity_eras(id, continuity_id),

    FOREIGN KEY(source_id)
        REFERENCES chronology_sources(id)
        ON DELETE RESTRICT,

    FOREIGN KEY(book_id)
        REFERENCES books(id)
        ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_chronology_continuity_year
ON chronology_placements(
    continuity_id,
    fictional_start_year,
    fictional_end_year
);

CREATE INDEX IF NOT EXISTS idx_chronology_continuity_order
ON chronology_placements(
    continuity_id,
    relative_order
);

CREATE INDEX IF NOT EXISTS idx_chronology_book
ON chronology_placements(book_id);

CREATE INDEX IF NOT EXISTS idx_chronology_source
ON chronology_placements(source_id);

-- Register known continuity identities without assigning
-- any comics or claiming specific fictional dates.

INSERT OR IGNORE INTO universe_continuities (
    id, universe_id, name, calendar
)
VALUES
    (
        'star-wars-canon',
        'star-wars',
        'Canon',
        'bby_aby'
    ),
    (
        'star-wars-legends',
        'star-wars',
        'Legends',
        'bby_aby'
    ),
    (
        'marvel-earth-616',
        'marvel',
        'Earth-616',
        'relative'
    ),
    (
        'marvel-earth-1610',
        'marvel',
        'Ultimate - Earth-1610',
        'relative'
    ),
    (
        'marvel-earth-6160',
        'marvel',
        'Ultimate - Earth-6160',
        'relative'
    ),
    (
        'marvel-earth-295',
        'marvel',
        'Age of Apocalypse - Earth-295',
        'relative'
    ),
    (
        'marvel-earth-311',
        'marvel',
        'Marvel 1602 - Earth-311',
        'gregorian'
    ),
    (
        'marvel-earth-811',
        'marvel',
        'Days of Future Past - Earth-811',
        'gregorian'
    ),
    (
        'marvel-earth-928',
        'marvel',
        'Marvel 2099 - Earth-928',
        'gregorian'
    ),
    (
        'dc-pre-crisis',
        'dc',
        'Pre-Crisis',
        'relative'
    ),
    (
        'dc-post-crisis',
        'dc',
        'Post-Crisis',
        'relative'
    ),
    (
        'dc-new-52',
        'dc',
        'New 52',
        'relative'
    ),
    (
        'dc-rebirth',
        'dc',
        'Rebirth era',
        'relative'
    ),
    (
        'transformers-idw-2005',
        'transformers',
        'IDW 2005 continuity',
        'relative'
    ),
    (
        'transformers-idw-2019',
        'transformers',
        'IDW 2019 continuity',
        'relative'
    ),
    (
        'transformers-energon',
        'transformers',
        'Energon Universe',
        'relative'
    ),
    (
        'spawn-universe',
        'spawn',
        'Spawn Universe',
        'relative'
    ),
    (
        'invincible-universe',
        'invincible',
        'Invincible Universe',
        'relative'
    );
`)

	if err != nil {
		return err
	}

	return tx.Commit()
}
