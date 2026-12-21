package database

import (
	"context"
	"path/filepath"
	"testing"
)

func TestJourneyRefreshAndAccountIsolation(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "journeys.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	_, err = db.Exec(`INSERT INTO users(id,username,password_hash,role) VALUES('a','alpha','fixture','reader'),('b','beta','fixture','reader');
 INSERT INTO catalog_sources(id,name,reference) VALUES('source','Synthetic order','fixture');
 INSERT INTO catalog_reading_lists(id,source_id,source_path,name,entry_count) VALUES(1,'source','fixture.cbl','Synthetic',2);
 INSERT INTO catalog_comics(id,identity_hash,series_name,issue_number,match_key,reference_json) VALUES(1,'one','Synthetic','1','one','{"series":"Synthetic","number":"1"}'),(2,'annual','Synthetic','1','annual','{"series":"Synthetic","number":"1","numberKind":"annual"}');
 INSERT INTO catalog_reading_entries(list_id,position,comic_id) VALUES(1,1,1),(1,2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	id, err := StartCatalogJourney(ctx, db, "a", 1)
	if err != nil {
		t.Fatal(err)
	}
	j, err := GetJourney(ctx, db, "a", id, 0, 48)
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Steps) != 2 || j.Steps[0].Status != "missing" {
		t.Fatalf("unexpected journey %+v", j)
	}
	first := j.Steps[0].ID
	if position, e := JourneyPosition(ctx, db, "a", id, "", "resume"); e != nil || position != 1 {
		t.Fatal("resume skipped missing issue", e)
	}
	if err = SetJourneyState(ctx, db, "a", id, first, "complete", ""); err != nil {
		t.Fatal(err)
	}
	if position, e := JourneyPosition(ctx, db, "a", id, "", "resume"); e != nil || position != 2 {
		t.Fatal("resume did not advance after completion", e)
	}
	if err = SetJourneyState(ctx, db, "b", id, first, "complete", ""); err == nil {
		t.Fatal("cross-account write accepted")
	}
	if _, err = GetJourney(ctx, db, "b", id, 0, 48); err == nil {
		t.Fatal("cross-account read accepted")
	}
	_, err = db.Exec(`DELETE FROM catalog_reading_lists WHERE id=1; DELETE FROM catalog_comics; INSERT INTO catalog_reading_lists(id,source_id,source_path,name,entry_count) VALUES(7,'source','fixture.cbl','Updated',2); INSERT INTO catalog_comics(id,identity_hash,series_name,issue_number,match_key,reference_json) VALUES(11,'one','Synthetic','1','one','{"series":"Synthetic","number":"1"}'),(12,'annual','Synthetic','1','annual','{"series":"Synthetic","number":"1","numberKind":"annual"}'); INSERT INTO catalog_reading_entries(list_id,position,comic_id) VALUES(7,2,11),(7,1,12);`)
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := StartCatalogJourney(ctx, db, "a", 7)
	if err != nil || refreshed != id {
		t.Fatal("journey identity changed", err)
	}
	j, err = GetJourney(ctx, db, "a", id, 0, 48)
	if err != nil {
		t.Fatal(err)
	}
	if j.Steps[1].ID != first || !j.Steps[1].Completed || j.Steps[0].Completed {
		t.Fatal("refresh lost or conflated issue completion")
	}
	if _, err = StartCatalogJourney(ctx, db, "b", 7); err != nil {
		t.Fatal(err)
	}
	j, err = GetJourney(ctx, db, "b", id, 0, 48)
	if err != nil || j.Completed != 0 {
		t.Fatal("new reader inherited completion", err)
	}
}

func TestJourneyOpensTranslatedAndUnopenedComics(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "translated.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	_, err = db.Exec(`INSERT INTO users(id,username,password_hash,role) VALUES('a','alpha','fixture','reader');
 INSERT INTO books(id,title,path,relative_path,format,size,modified,page_count,library_id) VALUES('german','Spawn 21','a.cbz','a.cbz','cbz',500,1797859453127720532,50,'default'),('english','Spawn 44','b.cbz','b.cbz','cbz',600,20,0,'default');
 INSERT INTO catalog_sources(id,name,reference) VALUES('source','Synthetic order','fixture');
 INSERT INTO catalog_reading_lists(id,source_id,source_path,name,entry_count) VALUES(1,'source','fixture.cbl','Synthetic',3);
 INSERT INTO catalog_comics(id,identity_hash,series_name,issue_number,match_key,reference_json) VALUES(1,'one','Spawn','42','one','{"series":"Spawn","number":"42"}'),(2,'two','Spawn','44','two','{"series":"Spawn","number":"44"}'),(3,'three','Spawn','45','three','{"series":"Spawn","number":"45"}');
 INSERT INTO catalog_reading_entries(list_id,position,comic_id) VALUES(1,1,1),(1,2,2),(1,3,3);
 INSERT INTO catalog_comic_matches(comic_id,book_id,status,evidence) VALUES(1,'german','matched','collected_edition'),(2,'english','matched','');
 UPDATE catalog_matching_state SET dirty=0 WHERE id=1;`)
	if err != nil {
		t.Fatal(err)
	}
	id, err := StartCatalogJourney(ctx, db, "a", 1)
	if err != nil {
		t.Fatal(err)
	}
	j, err := GetJourney(ctx, db, "a", id, 0, 48)
	if err != nil {
		t.Fatal(err)
	}
	if j.Steps[0].Status != "owned" || j.Steps[1].Status != "owned" || j.Steps[2].Status != "missing" {
		t.Fatalf("unexpected ownership %+v", j.Steps)
	}
	if e := j.Steps[0].Editions[0]; e.PageEnd != nil || e.StartEvidence != "archive_start" {
		t.Fatalf("translation claims a verified range %+v", e)
	}
	if err = SaveJourneyResume(ctx, db, "a", id, j.Steps[0].ID, JourneyResume{BookID: "german", Page: 1, Modified: 1797859453127720400, Size: 500}); err != nil {
		t.Fatal("translated comic cannot be opened", err)
	}
	if j, err = GetJourney(ctx, db, "a", id, 0, 48); err != nil || j.Steps[0].Resume == nil {
		t.Fatal("reading position not kept", err)
	}
	if err = SaveJourneyResume(ctx, db, "a", id, j.Steps[0].ID, JourneyResume{BookID: "german", Page: 1, Modified: 1797859453127000000, Size: 500}); err == nil {
		t.Fatal("changed file accepted")
	}
}
