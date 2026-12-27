package lore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"

	"hermes/internal/database"
	"hermes/internal/readinglist"
)

// storyOrdersVersion changes when the table below or the way it is
// imported changes.
const storyOrdersVersion = "1"

// storyOrder names reading lists that follow one fictional
// continuity from beginning to end. Only lists whose authors order
// the issues by story belong here.
type storyOrder struct {
	continuity string
	id         string
	name       string
	reference  string
	files      []string

	// The issue that ends or precedes this part of the lists.
	until, after string
}

const (
	cbro = "https://comicbookreadingorders.com/"
	cmro = "https://cmro.travis-starnes.com/"
	cbh  = "https://www.comicbookherald.com/"

	dcMaster = "DC/Master Reading Order/CBRO - With Events/[DC Comics] "
	crisis   = "Crisis on Infinite Earths #12"
)

func numbered(pattern string, first, last int) []string {
	files := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		files = append(files, fmt.Sprintf(pattern, i))
	}

	return files
}

var storyOrders = []storyOrder{
	{
		continuity: "dc-pre-crisis", id: "cbro-dc-pre-crisis",
		name: "Comic Book Reading Orders", reference: cbro,
		files: numbered(dcMaster+"DC Master Reading Order Part #%02d (WEB-CBRO).cbl", 1, 1),
		until: crisis,
	},
	{
		continuity: "dc-post-crisis", id: "cbro-dc-post-crisis",
		name: "Comic Book Reading Orders", reference: cbro,
		// Part 8 collects stories outside the continuity.
		files: numbered(dcMaster+"DC Master Reading Order Part #%02d (WEB-CBRO).cbl", 1, 7),
		after: crisis,
	},
	{
		continuity: "dc-new-52", id: "cbro-dc-new-52",
		name: "Comic Book Reading Orders", reference: cbro,
		files: append(
			numbered(dcMaster+"New 52 Reading Order- New Part #%d (WEB-CBRO).cbl", 1, 3),
			dcMaster+"DC You (WEB-CBRO).cbl",
		),
	},
	{
		continuity: "dc-rebirth", id: "cbro-dc-rebirth",
		name: "Comic Book Reading Orders", reference: cbro,
		files: append(
			numbered(dcMaster+"DC Rebirth- DC Rebirth Part #%d (WEB-CBRO).cbl", 1, 3),
			dcMaster+"DC Master Reading Order- Infinite Frontier (WEB-CBRO).cbl",
			dcMaster+"Dawn of DC (WEB-CBRO).cbl",
		),
	},
	{
		continuity: "marvel-earth-616", id: "cmro-earth-616",
		name: "Complete Marvel Reading Order", reference: cmro,
		files: numbered("Marvel/Master Reading Order/CMRO/Core/[Marvel] CMRO Core Reading Order-Part %02d.cbl", 1, 25),
	},
	{
		continuity: "marvel-earth-1610", id: "cmro-earth-1610",
		name: "Complete Marvel Reading Order", reference: cmro,
		files: []string{"Marvel/Master Reading Order/CMRO/Misc/[Marvel] CMRO Ultimate Reading Order.cbl"},
	},
	{
		continuity: "marvel-earth-928", id: "cmro-earth-928",
		name: "Complete Marvel Reading Order", reference: cmro,
		files: []string{"Marvel/Master Reading Order/CMRO/Misc/[Marvel] CMRO M2099 Reading Order.cbl"},
	},
	{
		continuity: "marvel-earth-295", id: "cbro-earth-295",
		name: "Comic Book Reading Orders", reference: cbro,
		files: []string{"Marvel/Events/CBRO/1992-1999 - Part 5/[Marvel] Age of Apocalypse (WEB-CBRO).cbl"},
	},
	{
		continuity: "marvel-earth-311", id: "cbro-earth-311",
		name: "Comic Book Reading Orders", reference: cbro,
		files: []string{"Marvel/Events/CBRO/2002-2007 - Part 7/[Marvel] Marvel 1602 (WEB-CBRO).cbl"},
	},
	{
		continuity: "marvel-earth-811", id: "cbro-earth-811",
		name: "Comic Book Reading Orders", reference: cbro,
		files: []string{"Marvel/Events/CBRO/1972-1981 - Part 2/[Marvel] X-Men Days of Future Past (WEB-CBRO).cbl"},
	},
	{
		continuity: "marvel-earth-6160", id: "cbh-earth-6160",
		name: "Comic Book Herald", reference: cbh,
		files: []string{"Marvel/Events/CBH/[Marvel] [2024-2026] The New Marvel Ultimate Universe 2.0 (CBH).cbl"},
	},
	{
		continuity: "spawn-universe", id: "cbro-spawn",
		name: "Comic Book Reading Orders", reference: cbro,
		files: []string{"Image/Characters/Spawn/[Image] [1992-Present] Spawn (WEB-CBRO).cbl"},
	},
	{
		continuity: "invincible-universe", id: "kcv-invincible",
		name: "CBL ReadingLists", reference: "https://github.com/DieselTech/CBL-ReadingLists",
		files: []string{"Image/Master Reading Order/Invincible Universe/[Image] Invincible Universe (WEB-KCV).cbl"},
	},
	{
		continuity: "transformers-idw-2005", id: "cbro-transformers-idw",
		name: "Comic Book Reading Orders", reference: cbro,
		files: []string{"IDW/Characters/Transformers/[IDW] [2005-2017] Transformers (CBRO).cbl"},
	},
	{
		continuity: "transformers-energon", id: "cbh-energon",
		name: "Comic Book Herald", reference: cbh,
		files: []string{"Image/Master Reading Order/Energon Universe/[Image] [2023-Present] Energon Universe (CBH).cbl"},
	},
	{
		continuity: "star-wars-canon", id: "cbro-star-wars-canon",
		name: "Comic Book Reading Orders", reference: cbro,
		files: []string{"Marvel/Star Wars/[Marvel] Star Wars (WEB-CBRO).cbl"},
	},
	{
		continuity: "star-wars-legends", id: "cbro-star-wars-legends",
		name: "Comic Book Reading Orders", reference: cbro,
		files: []string{"Dark Horse/Star Wars/[Dark Horse] Star Wars (WEB-CBRO).cbl"},
	},
}

// ImportStoryOrders fills the fictional continuities from the reading
// lists in root. Unchanged lists are skipped; a missing or damaged
// list keeps the previous import.
func ImportStoryOrders(ctx context.Context, db *sql.DB, root string) error {
	for _, order := range storyOrders {
		if err := ctx.Err(); err != nil {
			return err
		}

		input, err := order.read(root)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			log.Printf("Story order %s: %v", order.id, err)
			continue
		}

		var version string

		err = db.QueryRowContext(ctx,
			`SELECT version FROM chronology_sources WHERE id = ?`, input.Source.ID,
		).Scan(&version)

		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if version == input.Source.Version {
			continue
		}

		result, err := database.ImportChronology(db, input)
		if err != nil {
			return fmt.Errorf("story order %s: %w", order.id, err)
		}

		log.Printf("Story order %s: %d issues", order.id, result.Imported)
	}

	return nil
}

func (o storyOrder) read(root string) (database.ChronologyImportInput, error) {
	input := database.ChronologyImportInput{
		ContinuityID: o.continuity,
		Source: database.ChronologyImportSource{
			ID: o.id, Name: o.name, Reference: o.reference, Kind: "curated",
		},
	}

	hash := sha256.New()
	hash.Write([]byte(storyOrdersVersion + o.until + "\x00" + o.after))

	seen := make(map[string]int)
	active := o.after == ""

	for _, name := range o.files {
		data, err := readPack(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return input, err
		}

		hash.Write(data)

		list, err := readinglist.ParseCBL(bytes.NewReader(data))
		if err != nil {
			return input, fmt.Errorf("%s: %w", filepath.Base(name), err)
		}

		for _, entry := range list.Entries {
			title := entry.Comic.Series + " #" + entry.Comic.Number

			if !active {
				active = title == o.after
				continue
			}

			key := title + "|" + entry.RawVolume
			seen[key]++

			position := len(input.Items) + 1

			input.Items = append(input.Items, database.ChronologyImportItem{
				Key:           fmt.Sprintf("%s|%d", key, seen[key]),
				Title:         title,
				Comic:         entry.Comic,
				RelativeOrder: &position,
				Precision:     "relative",
				Confidence:    "supported",
				Reference:     o.reference,
				Notes:         list.Name,
			})

			if title == o.until {
				active = false
			}
		}

		if o.until != "" && !active {
			break
		}
	}

	if len(input.Items) == 0 {
		return input, fmt.Errorf("no issues found")
	}

	input.Source.Version = hex.EncodeToString(hash.Sum(nil))[:16]

	return input, nil
}
