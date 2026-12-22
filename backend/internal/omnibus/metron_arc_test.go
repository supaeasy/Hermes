package omnibus

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLookupArc(t *testing.T) {
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("foreign server asked for %s", r.URL)
	}))
	defer foreign.Close()

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.URL.Path == "/api/arc/" && r.URL.Query().Get("name") == "Twice":
			fmt.Fprint(w, `{"results":[{"id":1,"name":"Twice"},{"id":2,"name":"twice "}]}`)
		case r.URL.Path == "/api/arc/":
			fmt.Fprint(w, `{"results":[{"id":9,"name":"Blackest Night Prelude"},{"id":7,"name":"Blackest Night"}]}`)
		case r.URL.Path == "/api/arc/7/issue_list/" && r.URL.Query().Get("page") == "":
			fmt.Fprintf(w, `{"next":"%s/api/arc/7/issue_list/?page=2","results":[{"series":{"name":"Green Lantern","year_began":2005},"number":"43"}]}`, server.URL)
		case r.URL.Path == "/api/arc/7/issue_list/":
			fmt.Fprintf(w, `{"next":"%s/api/arc/7/issue_list/?page=3","results":[{"series":{"name":"Blackest Night","year_began":2009},"number":"1"}]}`, foreign.URL)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider, err := NewMetronHashProvider(MetronConfig{
		Enabled: true, BaseURL: server.URL, Username: "user", Password: "secret",
		AllowInsecureHTTP: true, MaxRetries: 0,
	})
	if err != nil {
		t.Fatal(err)
	}

	issues, err := provider.LookupArc(context.Background(), "blackest night")
	if err != nil {
		t.Fatal(err)
	}

	want := []MetronArcIssue{{"Green Lantern", 2005, "43"}, {"Blackest Night", 2009, "1"}}
	if fmt.Sprint(issues) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", issues, want)
	}

	// Two arcs of the same name cannot be told apart.
	if issues, err := provider.LookupArc(context.Background(), "Twice"); err != nil || issues != nil {
		t.Fatalf("ambiguous arc returned %v, %v", issues, err)
	}
}
