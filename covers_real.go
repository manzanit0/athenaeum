//go:build !fakecovers

package main

import (
	"github.com/manzanit0/athenaeum/internal/catalogue"
	"github.com/manzanit0/athenaeum/internal/covers"
)

// coverFinder returns what searches the internet for covers; nil means
// Open Library and Google Books.
func coverFinder() *covers.Finder {
	return nil
}

// bookCatalogue returns the catalogues that the details of books are
// looked up in; nil means Open Library and Google Books.
func bookCatalogue() *catalogue.Catalogue {
	return nil
}
