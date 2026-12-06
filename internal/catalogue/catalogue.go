// Package catalogue looks books up in the catalogues of the internet:
// what they are called, who wrote and published them, and when.
//
// Every source is asked at the same time. A record found by the ISBN
// describes the very edition asked for; one found by title and author
// may be another edition of the same work, which is why every record
// says how it was found.
package catalogue

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	// maxAnswerBytes bounds how large an answer a source may send.
	maxAnswerBytes = 2 << 20
	// perSource is how many records one search takes from a source.
	perSource = 3
	// userAgent names the application to the websites it asks.
	userAgent = "athenaeum (self-hosted ebook library)"
	// defaultTimeout bounds how long a search waits for its sources.
	defaultTimeout = 15 * time.Second
)

// Query says which book to look up.
type Query struct {
	// Title is the book title.
	Title string
	// Author is the name of one author.
	Author string
	// ISBN is the International Standard Book Number, in any notation.
	ISBN string
}

// Record is what a catalogue holds about a book.
type Record struct {
	// Source is the name of the catalogue.
	Source string `json:"source"`
	// ByISBN reports whether the record was found by the ISBN, and so
	// describes the edition asked for.
	ByISBN bool `json:"by_isbn"`
	// Title is the book title.
	Title string `json:"title"`
	// Authors lists the authors.
	Authors []string `json:"authors"`
	// Publisher is the name of the publisher.
	Publisher string `json:"publisher"`
	// Published is the publication date as the catalogue writes it.
	Published string `json:"published"`
	// First reports whether Published is when the work first came out,
	// and not when one edition of it did.
	First bool `json:"first,omitempty"`
	// Language is the language of the book.
	Language string `json:"language"`
	// ISBN is the number of the edition.
	ISBN string `json:"isbn"`
	// Description is the summary of the book.
	Description string `json:"description"`
}

// Source is one catalogue.
type Source interface {
	// Name says which catalogue it is, in words for a person.
	Name() string
	// Look returns the records the catalogue holds for the book. It
	// returns nothing, and no error, when it has none.
	Look(ctx context.Context, q Query) ([]Record, error)
}

// Catalogue searches several sources.
type Catalogue struct {
	// Sources are asked in parallel.
	Sources []Source
	// Timeout bounds how long a search waits; zero means 15 seconds.
	Timeout time.Duration
}

// New returns a catalogue asking Open Library and Google Books.
func New() *Catalogue {
	return &Catalogue{Sources: []Source{NewOpenLibrary(), NewGoogleBooks()}}
}

// CleanISBN returns the digits, and the X of the check digit, of an
// ISBN written with spaces, hyphens or a prefix, and nothing when its
// length or its check digit is wrong.
func CleanISBN(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if (r >= '0' && r <= '9') || r == 'X' {
			b.WriteRune(r)
		}
	}
	digits := b.String()
	switch len(digits) {
	case 10:
		sum := 0
		for i, r := range digits {
			value := int(r - '0')
			if r == 'X' {
				if i != 9 {
					return ""
				}
				value = 10
			}
			sum += value * (10 - i)
		}
		if sum%11 != 0 {
			return ""
		}
	case 13:
		sum := 0
		for i, r := range digits {
			if r == 'X' {
				return ""
			}
			weight := 1
			if i%2 == 1 {
				weight = 3
			}
			sum += int(r-'0') * weight
		}
		if sum%10 != 0 {
			return ""
		}
	default:
		return ""
	}
	return digits
}

// Search asks every source about the book. It returns the records
// found, those found by ISBN first, and the names of the sources that
// could not be asked.
func (c *Catalogue) Search(ctx context.Context, q Query) ([]Record, []string) {
	q.Title, q.Author, q.ISBN = strings.TrimSpace(q.Title), strings.TrimSpace(q.Author), CleanISBN(q.ISBN)
	if q.Title == "" && q.ISBN == "" {
		return nil, nil
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type answer struct {
		at      int
		records []Record
		err     error
	}
	answers := make(chan answer, len(c.Sources))
	for i, source := range c.Sources {
		go func() {
			records, err := source.Look(ctx, q)
			answers <- answer{i, records, err}
		}()
	}
	found := make([][]Record, len(c.Sources))
	var failed []string
	for range c.Sources {
		a := <-answers
		if a.err != nil {
			failed = append(failed, c.Sources[a.at].Name())
		}
		found[a.at] = a.records
	}
	sort.Strings(failed)
	var records []Record
	for _, list := range found {
		records = append(records, list...)
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].ByISBN && !records[j].ByISBN })
	return records, failed
}

// fetcher is what the sources share: a client and the way to ask it.
type fetcher struct {
	client *http.Client
}

// newFetcher returns a fetcher that gives up after a while.
func newFetcher() fetcher {
	return fetcher{client: &http.Client{Timeout: 20 * time.Second}}
}

// get returns the body of the response to a GET request. A 404 answer
// is no error: it says the website has nothing, and returns nil.
func (f fetcher) get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAnswerBytes {
		return nil, fmt.Errorf("%s sent more than %d bytes", req.URL.Host, maxAnswerBytes)
	}
	return data, nil
}

// getJSON decodes the JSON answer to a GET request into v, and reports
// whether there was an answer.
func (f fetcher) getJSON(ctx context.Context, address string, v any) (bool, error) {
	data, err := f.get(ctx, address)
	if err != nil || data == nil {
		return false, err
	}
	return true, json.Unmarshal(data, v)
}
