// Package webtest stands in for the web, for tests.
package webtest

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/manzanit0/athenaeum/internal/web"
)

// What the one page of the stand-in says about its one book.
const (
	// URL is the address of the page.
	URL = "https://www.saltmarshbooks.example/the-quiet-tide"
	// Publisher is the publisher the page names.
	Publisher = "Saltmarsh Books"
	// Published is the year the page names.
	Published = "1981"
	// Author is the author the page names.
	Author = "Edda Voss"
	// Cost is what one search costs, in dollars.
	Cost = 0.02
)

// Web is a web of one page, found by every search but one for
// "Nowhere", which finds nothing.
type Web struct {
	// Delay is how long a search and a page take to arrive.
	Delay time.Duration
}

// Search implements web.Research.
func (w Web) Search(_ context.Context, query string) ([]web.Hit, float64, error) {
	time.Sleep(w.Delay)
	if strings.Contains(query, "Nowhere") {
		return nil, Cost, nil
	}
	return []web.Hit{{Title: "The Quiet Tide | Saltmarsh Books", URL: URL}}, Cost, nil
}

// Read implements web.Research.
func (w Web) Read(_ context.Context, address string) (web.Page, error) {
	time.Sleep(w.Delay)
	if address != URL {
		return web.Page{}, errors.New("the website answered 404 Not Found")
	}
	return web.Page{URL: URL, Title: "The Quiet Tide | Saltmarsh Books",
		Text: "The Quiet Tide\nby " + Author + "\nFirst published by " + Publisher + " in " + Published + ".\nA winter on the saltings, told tide by tide."}, nil
}
