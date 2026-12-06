//go:build !fakemodel

package main

import (
	"context"

	"github.com/manzanit0/athenaeum/internal/restore"
	"github.com/manzanit0/athenaeum/internal/web"
)

// restoreModel returns the way to reach the language model that
// restores books; nil means Anthropic's.
func restoreModel() func(context.Context, string) (restore.Model, error) {
	return nil
}

// bookWeb returns the way to reach the web that the details of books
// are looked up on; nil means Anthropic's search.
func bookWeb() func(string) web.Research {
	return nil
}
