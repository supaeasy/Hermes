package database

import "testing"

func TestNormalizeIssueNumber(t *testing.T) {
	for number, want := range map[string]string{
		"005": "5", "5": "5", "[5]": "5", "0": "0", "000": "0",
		"0.5": "0.5", "007.1": "7.1", "12A": "12a", "[nn]": "nn", "": "",
	} {
		if got := NormalizeIssueNumber(number); got != want {
			t.Errorf("%q: got %q, want %q", number, got, want)
		}
	}
}
