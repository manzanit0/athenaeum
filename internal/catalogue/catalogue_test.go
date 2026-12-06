package catalogue_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/manzanit0/athenaeum/internal/catalogue"
	"github.com/manzanit0/athenaeum/internal/catalogue/cataloguetest"
)

// feed is what Google Books answers a search with.
const feed = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/terms">
  <entry>
    <title>Not this one</title>
    <dc:title>The Lead Line</dc:title>
    <dc:title>Three seasons</dc:title>
    <dc:creator>Hugh Carrow</dc:creator>
    <dc:publisher>Pendeen Press</dc:publisher>
    <dc:date>1974-03</dc:date>
    <dc:language>en</dc:language>
    <dc:description> Sounding by hand. </dc:description>
    <dc:identifier>abcDEF</dc:identifier>
    <dc:identifier>ISBN:0306406152</dc:identifier>
    <dc:identifier>ISBN:9780306406157</dc:identifier>
  </entry>
</feed>`

// websites serves what Open Library and Google Books answer with.
func websites(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /isbn/9780306406157.json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"title":"The Lead Line","subtitle":"Three seasons","publishers":["Pendeen Press"],
			"publish_date":"March 1974","languages":[{"key":"/languages/eng"}],
			"authors":[{"key":"/authors/OL1A"}],"works":[{"key":"/works/OL1W"}]}`)
	})
	mux.HandleFunc("GET /authors/OL1A.json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"name":"Hugh Carrow"}`)
	})
	mux.HandleFunc("GET /works/OL1W.json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"description":{"type":"/type/text","value":"Sounding by hand."}}`)
	})
	mux.HandleFunc("GET /search.json", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("title") != "The Lead Line" || r.URL.Query().Get("author") != "Carrow" {
			fmt.Fprint(w, `{"docs":[]}`)
			return
		}
		fmt.Fprint(w, `{"docs":[{"key":"/works/OL1W","title":"The Lead Line","author_name":["Hugh Carrow"],"language":["eng","fre"],"first_publish_year":1974}]}`)
	})
	mux.HandleFunc("GET /books/feeds/volumes", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "isbn:9780306406157" {
			fmt.Fprint(w, feed)
			return
		}
		http.Error(w, "busy", http.StatusServiceUnavailable)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

// both returns a catalogue asking the two sources at the given address.
func both(address string) *catalogue.Catalogue {
	open, google := catalogue.NewOpenLibrary(), catalogue.NewGoogleBooks()
	open.APIURL, google.FeedURL = address, address
	return &catalogue.Catalogue{Sources: []catalogue.Source{open, google}}
}

func TestSearchByISBNFindsTheEdition(t *testing.T) {
	records, failed := both(websites(t).URL).Search(context.Background(), catalogue.Query{ISBN: "978-0-306-40615-7"})
	if len(failed) != 0 || len(records) != 2 {
		t.Fatalf("found %d records and failed %v, want one from each source", len(records), failed)
	}
	open := records[0]
	if open.Source != "Open Library" || !open.ByISBN || open.Title != "The Lead Line: Three seasons" ||
		open.Publisher != "Pendeen Press" || open.Published != "March 1974" || open.Language != "eng" ||
		open.Description != "Sounding by hand." || len(open.Authors) != 1 || open.Authors[0] != "Hugh Carrow" {
		t.Errorf("Open Library holds %+v", open)
	}
	google := records[1]
	if google.Source != "Google Books" || !google.ByISBN || google.Title != "The Lead Line: Three seasons" ||
		google.ISBN != "9780306406157" || google.Published != "1974-03" || google.Description != "Sounding by hand." {
		t.Errorf("Google Books holds %+v", google)
	}
}

func TestSearchByTitleSaysSoAndNamesWhatFailed(t *testing.T) {
	records, failed := both(websites(t).URL).Search(context.Background(), catalogue.Query{Title: "The Lead Line", Author: "Carrow"})
	if len(failed) != 1 || failed[0] != "Google Books" {
		t.Errorf("failed = %v, want Google Books", failed)
	}
	if len(records) != 1 || records[0].ByISBN || records[0].Language != "" || records[0].Description != "Sounding by hand." {
		t.Errorf("records = %+v, want one found by title, with no language to go by", records)
	}
	if records[0].Published != "1974" || !records[0].First {
		t.Errorf("records = %+v, want the year the work was first published, said to be that", records)
	}
}

func TestSearchNeedsSomethingToSearchFor(t *testing.T) {
	if records, failed := cataloguetest.Catalogue().Search(context.Background(), catalogue.Query{ISBN: "123"}); records != nil || failed != nil {
		t.Errorf("a search for nothing found %v and failed %v", records, failed)
	}
}

func TestCleanISBNChecksTheNumber(t *testing.T) {
	for written, want := range map[string]string{
		"978-0-306-40615-7":  "9780306406157",
		"ISBN 0 306 40615 2": "0306406152",
		"080442957X":         "080442957X",
		"9780306406158":      "",
		"0306406153":         "",
		"12345":              "",
	} {
		if got := catalogue.CleanISBN(written); got != want {
			t.Errorf("CleanISBN(%q) = %q, want %q", written, got, want)
		}
	}
}
