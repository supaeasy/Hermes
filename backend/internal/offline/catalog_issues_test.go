package offline

import "testing"

func TestIssueReference(t *testing.T) {
	for reference, want := range map[string]int64{
		"https://www.comics.org/issue/2822767/": 2822767,
		"https://www.comics.org/issue/42":       42,
		"https://comicbookreadingorders.com/":   0,
		"https://www.comics.org/issue/x/":       0,
	} {
		if got := IssueReference(reference); got != want {
			t.Errorf("%q: got %d", reference, got)
		}
	}
}
