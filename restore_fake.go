//go:build fakemodel

package main

import (
	"context"
	"os"
	"time"

	"github.com/manzanit0/athenaeum/internal/restore"
	"github.com/manzanit0/athenaeum/internal/restore/restoretest"
	"github.com/manzanit0/athenaeum/internal/web"
	"github.com/manzanit0/athenaeum/internal/web/webtest"
)

// restoreModel returns a stand-in for the language model that restores
// books. It declines a book after the sample with the reason kept in the
// file named by FAKE_MODEL_DECLINE_FILE, when that file exists. It only
// exists in binaries built with the fakemodel tag, which the end-to-end
// tests use.
func restoreModel() func(context.Context, string) (restore.Model, error) {
	return func(context.Context, string) (restore.Model, error) {
		reason, _ := os.ReadFile(os.Getenv("FAKE_MODEL_DECLINE_FILE"))
		return &restoretest.Model{Name: restore.DefaultModel, Decline: string(reason), Tokens: 1200}, nil
	}
}

// bookWeb returns a stand-in for the web that the details of books are
// looked up on, in the same binaries. It is slow enough for what the
// search is doing to be seen.
func bookWeb() func(string) web.Research {
	return func(string) web.Research { return webtest.Web{Delay: 1200 * time.Millisecond} }
}
