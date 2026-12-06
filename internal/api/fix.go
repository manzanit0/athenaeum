package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/manzanit0/athenaeum/internal/catalogue"
	"github.com/manzanit0/athenaeum/internal/convert"
	"github.com/manzanit0/athenaeum/internal/fix"
	"github.com/manzanit0/athenaeum/internal/restore"
	"github.com/manzanit0/athenaeum/internal/store"
	"github.com/manzanit0/athenaeum/internal/web"
)

// How an EPUB can be made for a book that has none.
const (
	// epubByConverting is a book with a file the converters read.
	epubByConverting = "convert"
	// epubByRestoring is a book whose only source is a scanned PDF,
	// which the language model reads.
	epubByRestoring = "restore"
)

// What looking up the details of a book is expected to cost, in
// dollars. The model reads the pages without writing them out, so a
// page costs far less than restoring it does.
const (
	// detailsBaseLow is the least the search costs before any page.
	detailsBaseLow = 0.01
	// detailsBaseHigh is the most the search costs before any page.
	detailsBaseHigh = 0.03
	// detailsPageLow is the least a page costs to read.
	detailsPageLow = 0.004
	// detailsPageHigh is the most a page costs to read.
	detailsPageHigh = 0.012
	// detailsLeastLimit is the least the search is allowed to cost
	// before it is stopped: enough for the web to be searched when the
	// book and the catalogues give too little.
	detailsLeastLimit = 1
)

// surveys remembers what the pages of PDFs hold, so that a book page
// does not read a whole PDF every time it is opened.
type surveys struct {
	// mu guards seen.
	mu sync.Mutex
	// seen holds the surveys by the path of the file.
	seen map[string]surveyed
}

// surveyed is the survey of a file as it was when it was read.
type surveyed struct {
	// size is the size of the file.
	size int64
	// changed is when the file last changed.
	changed time.Time
	// survey counts its pages by what they hold.
	survey restore.Survey
	// err is why the file could not be read.
	err error
}

// of returns what the pages of the PDF at path hold.
func (s *surveys) of(path string) (restore.Survey, error) {
	info, err := os.Stat(path)
	if err != nil {
		return restore.Survey{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if kept, ok := s.seen[path]; ok && kept.size == info.Size() && kept.changed.Equal(info.ModTime()) {
		return kept.survey, kept.err
	}
	survey, err := restore.Inspect(path)
	if s.seen == nil {
		s.seen = map[string]surveyed{}
	}
	s.seen[path] = surveyed{size: info.Size(), changed: info.ModTime(), survey: survey, err: err}
	return survey, err
}

// gaps says what a book is missing and what filling it would take.
type gaps struct {
	// Cover says what is wrong with the cover: "missing", "small" or
	// nothing.
	Cover string `json:"cover"`
	// Details reports whether the details are worth looking up.
	Details bool `json:"details"`
	// EPUB says how an EPUB can be made for a book without one:
	// "convert", "restore" or nothing.
	EPUB string `json:"epub"`
	// Suggest says what looking up the details would involve.
	Suggest detailsOutlook `json:"suggest"`
}

// detailsOutlook says what looking up the details of a book would
// involve.
type detailsOutlook struct {
	// Configured reports whether the key of the language model is
	// known.
	Configured bool `json:"configured"`
	// Pages is how many pages of the book would be sent.
	Pages int `json:"pages"`
	// CostLow is the least the search is expected to cost, in dollars.
	CostLow float64 `json:"cost_low"`
	// CostHigh is the most the search is expected to cost.
	CostHigh float64 `json:"cost_high"`
	// Limit is the cost at which the search is stopped.
	Limit float64 `json:"limit"`
}

// catalogue returns where the details of books are looked up.
func (s *Server) catalogue() *catalogue.Catalogue {
	s.catalogueOnce.Do(func() {
		if s.Catalogue == nil {
			s.Catalogue = catalogue.New()
		}
	})
	return s.Catalogue
}

// web returns the web for the language model to look a book up on, or
// nil when the key of the model is not known.
func (s *Server) web() web.Research {
	key, err := s.modelKey()
	switch {
	case err != nil || key == "":
		return nil
	case s.Web != nil:
		return s.Web(key)
	}
	return restore.Research(key, restore.DefaultModel)
}

// detailsOutlook works out what looking up the details of book would
// involve.
func (s *Server) detailsOutlook(book *store.Book) (detailsOutlook, error) {
	setup, err := s.setup()
	if err != nil {
		return detailsOutlook{}, err
	}
	out := detailsOutlook{Configured: setup.Configured}
	if source, ok := book.Format("pdf"); ok {
		// A PDF that cannot be read leaves the catalogues to go by.
		if survey, err := s.surveys.of(s.Library.FormatPath(book, source)); err == nil {
			out.Pages = min(len(restore.DetailPages(survey.Pages)), survey.Scans+survey.Text)
		}
	} else if source, ok := book.Format("epub"); ok {
		if pages, err := restore.PageCount(s.Library.FormatPath(book, source)); err == nil {
			out.Pages = len(restore.DetailPages(pages))
		}
	}
	out.CostLow = detailsBaseLow + float64(out.Pages)*detailsPageLow
	out.CostHigh = detailsBaseHigh + float64(out.Pages)*detailsPageHigh
	out.Limit = max(detailsLeastLimit, 3*out.CostHigh)
	return out, nil
}

// epubGap says how an EPUB can be made for book, or nothing when it
// has one or none can be made.
func (s *Server) epubGap(book *store.Book) string {
	if _, ok := book.Format("epub"); ok {
		return ""
	}
	if source, ok := book.Format("pdf"); ok {
		survey, err := s.surveys.of(s.Library.FormatPath(book, source))
		if err == nil && survey.Scans > survey.Text {
			return epubByRestoring
		}
	}
	for _, file := range book.Formats {
		if !convert.Kept(file.Format) && s.Tools.Supports(file.Format, "epub") {
			return epubByConverting
		}
	}
	return ""
}

// getGaps says what a book is missing.
func (s *Server) getGaps(w http.ResponseWriter, r *http.Request) {
	book, err := s.book(r)
	if err != nil {
		fail(w, err)
		return
	}
	outlook, err := s.detailsOutlook(book)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, gaps{
		Cover:   fix.Cover(s.Library.CoverPath(book)),
		Details: fix.Details(book.Metadata),
		EPUB:    s.epubGap(book),
		Suggest: outlook,
	})
}

// suggestDetails starts a job in which the language model looks up the
// details of a book, or, asked to check, also compares the details it
// has with what the book prints. The job ends with suggestions; the
// book is not changed.
func (s *Server) suggestDetails(w http.ResponseWriter, r *http.Request) {
	book, err := s.book(r)
	if err != nil {
		fail(w, err)
		return
	}
	outlook, err := s.detailsOutlook(book)
	switch {
	case err != nil:
		fail(w, err)
		return
	case !outlook.Configured:
		fail(w, errNoModelKey)
		return
	}
	check := strings.HasSuffix(r.URL.Path, "/check")
	kind, title := "details", fmt.Sprintf("Suggest details for %q", book.Title)
	if check {
		kind, title = "check", fmt.Sprintf("Check the details of %q", book.Title)
	}
	job, err := s.startTrackedJob(startedBy(r), kind, title, &book.ID, func(ctx context.Context, report func(any)) (any, error) {
		return s.lookUp(ctx, book.ID, outlook.Limit, check, report)
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// lookUp has the language model look up the details of the book with
// the given ID, and with check also compare the details it has with
// the book. Where the book and the catalogues leave details open, it
// searches the web. It is stopped once it has cost limit dollars, and
// tells report what it is doing.
func (s *Server) lookUp(ctx context.Context, id int64, limit float64, check bool, report func(any)) (*restore.Suggestions, error) {
	book, err := s.Store.Book(id)
	if err != nil {
		return nil, err
	}
	model, err := s.model(ctx)
	if err != nil {
		return nil, err
	}
	facets, err := s.Store.Facets(store.ListOptions{})
	if err != nil {
		return nil, err
	}
	opts := restore.DetailOptions{
		Model: model, Metadata: book.Metadata, ReplaceTitle: fix.FileNameTitle(book.Title),
		Catalogue: s.catalogue(), Limit: limit, Check: check,
		Web: s.web(), Progress: func(p restore.DetailProgress) { report(p) },
	}
	for _, tag := range facets.Tags {
		opts.Categories = append(opts.Categories, tag.Value)
	}
	// The PDF shows the pages as they were printed; an EPUB shows its first and last documents.
	for _, format := range []string{"pdf", "epub"} {
		if source, ok := book.Format(format); ok {
			opts.Source = s.Library.FormatPath(book, source)
			break
		}
	}
	found, err := restore.SuggestDetails(ctx, opts)
	if errors.Is(err, restore.ErrEncrypted) {
		return nil, errors.New("the PDF is encrypted")
	}
	return found, err
}
