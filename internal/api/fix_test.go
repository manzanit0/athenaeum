package api_test

import (
	"net/http"
	"testing"

	"github.com/manzanit0/athenaeum/internal/booktest"
	"github.com/manzanit0/athenaeum/internal/restore/restoretest"
	"github.com/manzanit0/athenaeum/internal/store"
)

// gaps is what a book is missing, as the API says it.
type gaps struct {
	// Cover says what is wrong with the cover.
	Cover string `json:"cover"`
	// Details reports whether the details are worth looking up.
	Details bool `json:"details"`
	// EPUB says how an EPUB can be made.
	EPUB string `json:"epub"`
	// Suggest says what looking up the details would involve.
	Suggest struct {
		// Configured reports whether the key of the language model is known.
		Configured bool `json:"configured"`
		// Pages is how many pages would be sent.
		Pages int `json:"pages"`
		// CostLow is the least the search is expected to cost.
		CostLow float64 `json:"cost_low"`
		// CostHigh is the most the search is expected to cost.
		CostHigh float64 `json:"cost_high"`
	} `json:"suggest"`
}

func TestGapsSayWhatABookIsMissing(t *testing.T) {
	e := newEnv(t)
	scanned := e.scannedBook()
	var got gaps
	e.do("GET", "/api/books/"+itoa(scanned.ID)+"/gaps", nil, http.StatusOK, &got)
	if got.Cover != "missing" || !got.Details || got.EPUB != "restore" {
		t.Errorf("a scanned PDF has gaps %+v, want no cover, details to look up and an EPUB to restore", got)
	}
	if got.Suggest.Configured || got.Suggest.Pages != 12 || got.Suggest.CostLow <= 0 || got.Suggest.CostHigh <= got.Suggest.CostLow {
		t.Errorf("looking up its details would involve %+v, want 12 pages and a cost, without a key", got.Suggest)
	}

	text := e.importFile("logbook.pdf", booktest.TextPDF(booktest.Book{Title: "The Harbour Logbook", Author: "Edda Voss"}))
	e.do("GET", "/api/books/"+itoa(text.ID)+"/gaps", nil, http.StatusOK, &got)
	if got.EPUB != "convert" {
		t.Errorf("a PDF with text has the EPUB gap %q, want one the converter fills", got.EPUB)
	}

	sample := e.importSample()
	e.do("GET", "/api/books/"+itoa(sample.ID)+"/gaps", nil, http.StatusOK, &got)
	if got.Cover != "small" || got.EPUB != "" || got.Suggest.Pages != 0 {
		t.Errorf("an EPUB with a tiny cover has gaps %+v, want only a small cover and no pages to send", got)
	}
	e.do("GET", "/api/books/999/gaps", nil, http.StatusNotFound, nil)
}

func TestSuggestDetailsNeedsAKeyAndLeavesTheBookAsItIs(t *testing.T) {
	e := newEnv(t)
	book := e.scannedBook()
	path := "/api/books/" + itoa(book.ID) + "/details/suggest"
	e.do("POST", path, nil, http.StatusConflict, nil)
	e.do("PUT", "/api/restore/key", map[string]string{"key": "sk-ant-test"}, http.StatusOK, nil)

	var job store.Job
	e.do("POST", path, nil, http.StatusAccepted, &job)
	job = e.wait(job)
	if job.Kind != "details" {
		t.Errorf("job = %+v", job)
	}
	var result struct {
		// Suggestions lists the values suggested.
		Suggestions []struct {
			// Field is the detail.
			Field string `json:"field"`
			// Value is the suggested value.
			Value string `json:"value"`
			// Source says where the value is from.
			Source string `json:"source"`
		} `json:"suggestions"`
		// Pages is how many pages were read.
		Pages int `json:"pages"`
		// Cost is what the search cost.
		Cost float64 `json:"cost"`
	}
	e.do("GET", "/api/jobs/"+itoa(job.ID), nil, http.StatusOK, &struct {
		// Result is the outcome of the job.
		Result any `json:"result"`
	}{Result: &result})
	found := map[string]string{}
	for _, s := range result.Suggestions {
		found[s.Field] = s.Value
	}
	if result.Pages != 1 || result.Cost <= 0 || found["publisher"] != "Pendeen Press" || found["isbn"] != restoretest.ISBN {
		t.Errorf("result = %+v, want a publisher and an ISBN after reading a page", result)
	}
	if _, ok := found["title"]; ok {
		t.Error("a title was suggested for a book whose title is fine")
	}
	var kept store.Book
	e.do("GET", "/api/books/"+itoa(book.ID), nil, http.StatusOK, &kept)
	if kept.Publisher != "" || kept.ISBN != "" {
		t.Errorf("the book was changed by the search: %+v", kept.Metadata)
	}
}
