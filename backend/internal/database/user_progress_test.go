package database

import (
	"strings"
	"testing"
)

func TestUserProgressQueries(t *testing.T) {
	db := newProgressTestDB(t)
	if err := SaveProgress(db, "book1", 20, true); err != nil {
		t.Fatal(err)
	}
	if err := CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,username,password_hash,role) VALUES('reader','reader','fixture','reader')`); err != nil {
		t.Fatal(err)
	}
	if err := SaveProgressForUser("reader", db, "book2", 17, false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		owner, status string
		count         int
	}{{"owner", "completed", 1}, {"reader", "completed", 0}, {"reader", "reading", 1}, {"owner", "reading", 0}} {
		result, err := ListBooksForUser(tc.owner, db, "", "", 48, 0, tc.status)
		if err != nil || result.Total != tc.count {
			t.Fatalf("%s %s total=%d err=%v", tc.owner, tc.status, result.Total, err)
		}
	}
	history, err := ContinueReadingForUser("reader", db, 12)
	if err != nil || len(history) != 1 || history[0].ID != "book2" {
		t.Fatalf("history %+v %v", history, err)
	}
	recent, err := RecentlyAddedForUser("reader", db, 12)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range recent {
		if b.ID == "book1" && b.Completed {
			t.Fatal("legacy completion leaked")
		}
	}
	if err := ResetProgressForUser("reader", db, "book1"); err != nil {
		t.Fatal(err)
	}
	p, err := GetProgressForUser("owner", db, "book1")
	if err != nil || !p.Completed || p.CurrentPage != 20 {
		t.Fatal("cross account reset")
	}
	// Hostile-looking IDs cannot alter the account predicate.
	result, err := ListBooksForUser("reader' OR 1=1 --", db, "", "", 48, 0, "reading")
	if err != nil || result.Total != 0 {
		t.Fatalf("owner literal isolation %d %v", result.Total, err)
	}
	if strings.Contains(progressSource("reader' OR 1=1 --"), "OR 1=1") {
		t.Fatal("unescaped identifier")
	}
	if _, err := ListSeriesForUser("reader", db, "", "", 48, 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err := ListUniversesForUser("reader", db); err != nil {
		t.Fatal(err)
	}
	if _, err := ListReadingTimelinesForUser("reader", db, 48, 0); err != nil {
		t.Fatal(err)
	}
}

func TestUserCatalogQuery(t *testing.T) {
	db, id := catalogBrowseFixture(t)
	if err := CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := GetCuratedOrderForUser("owner", db, id, 48, 0); err != nil {
		t.Fatal(err)
	}
}

func TestUserChronologyQuery(t *testing.T) {
	db, _ := chronologyConnectionFixture(t)
	if err := CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}
	result, err := GetContinuityChronologyForUser("owner", db, "star-wars-canon", 48, 0)
	if err != nil || len(result.Nodes) != 2 {
		t.Fatalf("chronology %d %v", len(result.Nodes), err)
	}
	if _, err := DiscoverAutomaticReadingOrdersForUser("owner", db, "star-wars"); err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverAutomaticSeriesOrdersForUser("owner", db, "star-wars"); err != nil {
		t.Fatal(err)
	}
}
