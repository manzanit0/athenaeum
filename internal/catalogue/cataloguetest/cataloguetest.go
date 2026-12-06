// Package cataloguetest stands in for the catalogues of the internet,
// for tests.
package cataloguetest

import (
	"context"
	"errors"

	"github.com/manzanit0/athenaeum/internal/catalogue"
)

// ISBN is the number the stand-in holds its one book under.
const ISBN = "9780306406157"

// Book is the one book the stand-in holds.
var Book = catalogue.Record{
	Title: "The Lead Line", Authors: []string{"Hugh Carrow"}, Publisher: "Pendeen Press", Published: "1974",
	Language: "en", ISBN: ISBN,
	Description: "Three seasons aboard a survey cutter, sounding the Western Approaches by hand.",
}

// Catalogue returns a catalogue with one source, which answers the
// same way every time: with its one book. A search for the title
// "Nothing" or "Nowhere" finds no book, and one for "Unreachable" fails, as a
// website that cannot be reached does.
func Catalogue() *catalogue.Catalogue {
	return &catalogue.Catalogue{Sources: []catalogue.Source{source{}}}
}

// source is a catalogue that holds one book.
type source struct{}

// Name implements catalogue.Source.
func (source) Name() string { return "Open Library" }

// Look implements catalogue.Source.
func (source) Look(_ context.Context, q catalogue.Query) ([]catalogue.Record, error) {
	switch q.Title {
	case "Unreachable":
		return nil, errors.New("connection refused")
	case "Nothing", "Nowhere":
		return nil, nil
	}
	record := Book
	record.Source, record.ByISBN = "Open Library", q.ISBN != ""
	return []catalogue.Record{record}, nil
}
