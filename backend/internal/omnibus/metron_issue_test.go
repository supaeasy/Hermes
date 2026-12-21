package omnibus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestLookupIssue(t *testing.T) {
	detail := `{"gcd_id":117873,"desc":" Polaris strikes. ","arcs":[{"name":"Joker: Last Laugh"}],
"characters":[{"name":"Batman"}],"teams":[{"name":"Justice League of America"}],"rating":{"name":"CCA"},
"credits":[{"creator":"Dan Raspler","role":[{"name":"Editor"}]}]}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		switch {
		case r.URL.Path == "/api/issue/7/":
			w.Write([]byte(detail))
		case query.Get("gcd_id") == "117873":
			w.Write([]byte(`{"results":[{"id":7}]}`))
		case query.Get("series_name") == "The Flash" && query.Get("series_year_began") == "1987" && query.Get("number") == "139":
			w.Write([]byte(`{"results":[{"id":8,"number":"139","series":{"name":"Flash Annual","year_began":1987}},
{"id":9,"number":"139","series":{"name":"Flash","year_began":1987}}]}`))
		case r.URL.Path == "/api/issue/9/":
			w.Write([]byte(`{"gcd_id":null,"desc":"","rating":{"name":"Unknown"}}`))
		case r.URL.Path == "/api/issue/":
			w.Write([]byte(`{"results":[]}`))
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	defer server.Close()

	provider, err := NewMetronHashProvider(MetronConfig{
		Enabled: true, BaseURL: server.URL, APIToken: "token", AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := provider.LookupIssue(context.Background(), 117873, "JLA", 1997, "59")
	if err != nil {
		t.Fatal(err)
	}

	want := &MetronIssue{
		Summary: "Polaris strikes.", StoryArcs: []string{"Joker: Last Laugh"}, Characters: []string{"Batman"},
		Teams: []string{"Justice League of America"}, Rating: "CCA",
		Credits: map[string][]string{"editor": {"Dan Raspler"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}

	// Without the number of the Grand Comics Database the name decides.
	if got, err := provider.LookupIssue(context.Background(), 5, "The Flash", 1987, "139"); err != nil || got == nil || got.Rating != "" {
		t.Fatalf("by name: %+v, %v", got, err)
	}

	if got, err := provider.LookupIssue(context.Background(), 6, "Nothing", 1990, "1"); err != nil || got != nil {
		t.Fatalf("unknown issue: %+v, %v", got, err)
	}

	// Another issue under the same name must not be used.
	detail = `{"gcd_id":1,"desc":"Wrong"}`
	if got, err := provider.LookupIssue(context.Background(), 117873, "", 0, ""); err != nil || got != nil {
		t.Fatalf("foreign issue: %+v, %v", got, err)
	}
}
