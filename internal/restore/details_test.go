package restore_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/manzanit0/athenaeum/internal/booktest"
	"github.com/manzanit0/athenaeum/internal/catalogue/cataloguetest"
	"github.com/manzanit0/athenaeum/internal/meta"
	"github.com/manzanit0/athenaeum/internal/restore"
	"github.com/manzanit0/athenaeum/internal/restore/restoretest"
	"github.com/manzanit0/athenaeum/internal/web/webtest"
)

// byField returns the suggestions by the detail they are for.
func byField(s *restore.Suggestions) map[string]restore.Suggestion {
	out := map[string]restore.Suggestion{}
	for _, suggestion := range s.Suggestions {
		out[suggestion.Field] = suggestion
	}
	return out
}

func TestDetailPagesAreTheFirstAndTheLast(t *testing.T) {
	if got := restore.DetailPages(5); len(got) != 5 {
		t.Errorf("a book of 5 pages shows %v, want all of them", got)
	}
	got := restore.DetailPages(40)
	if len(got) != 12 || got[0] != 1 || got[7] != 8 || got[8] != 37 || got[11] != 40 {
		t.Errorf("a book of 40 pages shows %v, want the first 8 and the last 4", got)
	}
}

func TestSuggestDetailsReadsTheBookAndFillsWhatIsEmpty(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Source: scanned(t, 12), Model: &restoretest.Model{Name: restore.DefaultModel, Tokens: 1000},
		Metadata:     meta.Metadata{Title: "lead_line_carrow_1974", Language: "en"},
		ReplaceTitle: true, Catalogue: cataloguetest.Catalogue(),
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := byField(got)
	if got.Pages != 1 || len(got.Found) != 1 || got.Cost <= 0 {
		t.Errorf("read %d pages, found it in %v and cost %v", got.Pages, got.Found, got.Cost)
	}
	if title := fields[restore.FieldTitle]; title.Value != "The Lead Line" || title.Replaces != "lead_line_carrow_1974" {
		t.Errorf("title = %+v, want the title of the record in place of the file name", title)
	}
	if isbn := fields[restore.FieldISBN]; isbn.Value != restoretest.ISBN || isbn.Source != "Copyright page, page 1" {
		t.Errorf("isbn = %+v, want the one read from the page", isbn)
	}
	if publisher := fields[restore.FieldPublisher]; publisher.Value != "Pendeen Press" || publisher.Source != "Open Library, by ISBN" {
		t.Errorf("publisher = %+v", publisher)
	}
	if _, ok := fields[restore.FieldLanguage]; ok {
		t.Error("a language was suggested although the book has one")
	}
	if _, ok := fields["series"]; ok {
		t.Error("a detail nobody asked for was kept")
	}
	if len(got.Suggestions) != 7 || got.Suggestions[0].Field != restore.FieldTitle {
		t.Errorf("suggestions = %+v, want seven with the title first", got.Suggestions)
	}
}

func TestSuggestDetailsWithoutPagesTakesTheEditionFromATitleMatch(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Model:     &restoretest.Model{Tokens: 1000},
		Metadata:  meta.Metadata{Title: "The Lead Line"},
		Catalogue: cataloguetest.Catalogue(),
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := byField(got)
	// With no ISBN to go by, the record that fits the book is better than nothing.
	for _, field := range []string{restore.FieldPublisher, restore.FieldPublished, restore.FieldISBN} {
		if s := fields[field]; s.Value == "" || !strings.Contains(s.Source, "by title and author") {
			t.Errorf("%s = %+v, want it taken from the record found by title, and said to be", field, s)
		}
	}
	if s, ok := fields[restore.FieldTitle]; ok {
		t.Errorf("title = %+v was suggested for a book whose title is fine", s)
	}
	if authors := fields[restore.FieldAuthors]; authors.Value != "Hugh Carrow" || !strings.Contains(authors.Source, "by title and author") {
		t.Errorf("authors = %+v", authors)
	}
	if fields[restore.FieldDescription].Value == "" {
		t.Error("the description of the record was not suggested")
	}
}

func TestSuggestDetailsFindsNothing(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Model: &restoretest.Model{Tokens: 1000}, Metadata: meta.Metadata{Title: "Nothing"}, Catalogue: cataloguetest.Catalogue(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Suggestions) != 0 || len(got.Found) != 0 {
		t.Errorf("got %+v, want nothing", got)
	}
}

func TestSuggestDetailsStopsAtItsLimit(t *testing.T) {
	_, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Source: scanned(t, 12), Model: &restoretest.Model{Name: restore.DefaultModel, Tokens: 100_000},
		Metadata: meta.Metadata{Title: "Soundings"}, Catalogue: cataloguetest.Catalogue(), Limit: 0.5,
	})
	if err == nil || !strings.Contains(err.Error(), "more than the $0.50") {
		t.Fatalf("err = %v, want the search stopped for its cost", err)
	}
}

func TestCheckDetailsReplacesWhatTheBookShowsToBeWrong(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Source: scanned(t, 12), Model: &restoretest.Model{Name: restore.DefaultModel, Tokens: 1000},
		Metadata: meta.Metadata{
			Title: "The Lead Line", Authors: []string{"Carrow, Hugh"}, Publisher: "Pendeen",
			Published: "1979", Language: "en-GB", Description: "Mine.",
		},
		Check: true, Catalogue: cataloguetest.Catalogue(),
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := byField(got)
	if publisher := fields[restore.FieldPublisher]; publisher.Value != "Pendeen Press" || publisher.Replaces != "Pendeen" {
		t.Errorf("publisher = %+v, want the one of the record found by the ISBN the book prints", publisher)
	}
	if authors := fields[restore.FieldAuthors]; authors.Value != "Hugh Carrow" || authors.Replaces != "Carrow, Hugh" {
		t.Errorf("authors = %+v", authors)
	}
	if published := fields[restore.FieldPublished]; published.Replaces != "1979" {
		t.Errorf("published = %+v, want the year written down replaced", published)
	}
	if isbn := fields[restore.FieldISBN]; isbn.Value != restoretest.ISBN || isbn.Replaces != "" {
		t.Errorf("isbn = %+v, want the empty field filled", isbn)
	}
	if _, ok := fields[restore.FieldDescription]; ok {
		t.Error("the description the book has was questioned")
	}
	if len(got.Matches) != 2 || got.Matches[0] != restore.FieldTitle || got.Matches[1] != restore.FieldLanguage {
		t.Errorf("matches = %v, want the title and the language", got.Matches)
	}
}

func TestCheckDetailsLeavesWhatOnlyATitleMatchDisputes(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Model:    &restoretest.Model{Tokens: 1000},
		Metadata: meta.Metadata{Title: "The Lead Line", Authors: []string{"H. Carrow"}},
		Check:    true, Catalogue: cataloguetest.Catalogue(),
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := byField(got)
	if authors, ok := fields[restore.FieldAuthors]; ok {
		t.Errorf("authors = %+v were replaced on the word of a record that may be another edition", authors)
	}
	if len(got.Matches) != 1 || got.Matches[0] != restore.FieldTitle {
		t.Errorf("matches = %v, want the title", got.Matches)
	}
}

func TestSuggestDetailsReadsTheFirstDocumentsOfAnEPUB(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Source: epubOf(t), Model: &restoretest.Model{Tokens: 1000},
		Metadata: meta.Metadata{Title: "The Lead Line"}, Catalogue: cataloguetest.Catalogue(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Pages != 1 {
		t.Errorf("read %d pages of the EPUB, want one", got.Pages)
	}
	if isbn := byField(got)[restore.FieldISBN]; isbn.Source != "Copyright page, page 1" {
		t.Errorf("isbn = %+v, want it read from the first document", isbn)
	}
}

// epubOf writes an EPUB of two chapters and returns its path.
func epubOf(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.epub")
	data := booktest.EPUB(booktest.Book{Title: "The Lead Line", Author: "Hugh Carrow", Chapters: []string{"Soundings", "Homeward"}})
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSuggestDetailsTurnsToTheWebWhenTheCataloguesHoldNothing(t *testing.T) {
	var told []restore.DetailProgress
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Model: &restoretest.Model{Tokens: 1000}, Metadata: meta.Metadata{Title: "Nothing"},
		Catalogue: cataloguetest.Catalogue(), Web: webtest.Web{},
		Progress: func(p restore.DetailProgress) { told = append(told, p) },
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := byField(got)
	publisher := fields[restore.FieldPublisher]
	if publisher.Value != webtest.Publisher || publisher.Source != "saltmarshbooks.example" || publisher.URL != webtest.URL {
		t.Errorf("publisher = %+v, want the one the page of the web names, with the page", publisher)
	}
	if fields[restore.FieldAuthors].Value != webtest.Author || fields[restore.FieldPublished].Value != webtest.Published {
		t.Errorf("got %+v, want the author and the year of the page", got.Suggestions)
	}
	if isbn, ok := fields[restore.FieldISBN]; ok {
		t.Errorf("isbn = %+v was kept though the page does not print it", isbn)
	}
	want := []string{
		"Searched the catalogues for “Nothing”: nothing found",
		"Searched the web for “Nothing book”: 1 page",
		"Read saltmarshbooks.example",
	}
	if strings.Join(got.Steps, "|") != strings.Join(want, "|") {
		t.Errorf("steps = %q, want %q", got.Steps, want)
	}
	if got.Cost != webtest.Cost {
		t.Errorf("cost = %v, want that of one search of the web", got.Cost)
	}
	var nows []string
	for _, p := range told {
		if len(nows) == 0 || nows[len(nows)-1] != p.Now {
			nows = append(nows, p.Now)
		}
	}
	said := strings.Join(nows, "|")
	for _, now := range []string{"Starting", "Searching the catalogues", "Searching the web for “Nothing book”", "Reading saltmarshbooks.example"} {
		if !strings.Contains(said, now) {
			t.Errorf("the work said it was %q, and never %q", said, now)
		}
	}
}

func TestSuggestDetailsLeavesTheWebAloneWhenTheCataloguesAnswer(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Model: &restoretest.Model{Tokens: 1000}, Metadata: meta.Metadata{Title: "Soundings"},
		Catalogue: cataloguetest.Catalogue(), Web: webtest.Web{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Steps) != 1 || strings.Contains(got.Steps[0], "web") || got.Cost != 0 {
		t.Errorf("steps = %q at a cost of %v, want the catalogues alone", got.Steps, got.Cost)
	}
}

func TestSuggestDetailsSaysWhenTheWebHoldsNothingEither(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Model: &restoretest.Model{Tokens: 1000}, Metadata: meta.Metadata{Title: "Nowhere"},
		Catalogue: cataloguetest.Catalogue(), Web: webtest.Web{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Suggestions) != 0 || len(got.Steps) != 2 || got.Steps[1] != "Searched the web for “Nowhere book”: nothing found" {
		t.Errorf("got %+v, want nothing after a search of the web", got)
	}
}

func TestCheckDetailsNeverReplacesWhatIsWrittenDownFromTheWeb(t *testing.T) {
	got, err := restore.SuggestDetails(context.Background(), restore.DetailOptions{
		Model: &restoretest.Model{Tokens: 1000}, Check: true,
		Metadata:  meta.Metadata{Title: "Nothing", Publisher: "Another House", Published: "1981"},
		Catalogue: cataloguetest.Catalogue(), Web: webtest.Web{},
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := byField(got)
	if s, ok := fields[restore.FieldPublisher]; ok {
		t.Errorf("publisher = %+v replaced what is written down, from the web", s)
	}
	if fields[restore.FieldAuthors].Value != webtest.Author {
		t.Errorf("got %+v, want the author the book lacks filled in from the web", got.Suggestions)
	}
	if len(got.Matches) != 1 || got.Matches[0] != restore.FieldPublished {
		t.Errorf("matches = %q, want the year the web agrees with", got.Matches)
	}
}

func TestSuggestDetailsFilesTheBookUnderCategoriesTheLibraryHas(t *testing.T) {
	opts := restore.DetailOptions{
		Model: &restoretest.Model{Tokens: 1000}, Metadata: meta.Metadata{Title: "The Lead Line"},
		Catalogue: cataloguetest.Catalogue(), Categories: []string{"History", "Fiction"},
	}
	got, err := restore.SuggestDetails(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	filed := byField(got)[restore.FieldCategories]
	if filed.Value != "Fiction; Voyages / Surveying" || filed.Source != "Chosen by Claude · new: Voyages / Surveying" {
		t.Errorf("categories = %+v, want the one the library has as it writes it, and the new one named", filed)
	}

	opts.Categories = []string{"Fiction", "Voyages / Surveying"}
	if got, err = restore.SuggestDetails(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if filed = byField(got)[restore.FieldCategories]; filed.Source != "Chosen by Claude from the categories of the library" {
		t.Errorf("categories = %+v, want them said to be the library's own", filed)
	}

	// A book that is filed somewhere stays there, and a check files one that is not.
	opts.Metadata.Tags = []string{"Harbours"}
	if got, err = restore.SuggestDetails(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if filed, ok := byField(got)[restore.FieldCategories]; ok {
		t.Errorf("categories = %+v were suggested for a book that has some", filed)
	}
	opts.Metadata.Tags, opts.Check = nil, true
	if got, err = restore.SuggestDetails(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if filed = byField(got)[restore.FieldCategories]; filed.Value != "Fiction; Voyages / Surveying" || filed.Replaces != "" {
		t.Errorf("categories = %+v, want a check to file a book that has no categories", filed)
	}
	opts.Metadata.Tags = []string{"Harbours"}
	if got, err = restore.SuggestDetails(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if filed, ok := byField(got)[restore.FieldCategories]; ok {
		t.Errorf("categories = %+v were suggested by a check of a book that has some", filed)
	}
}
