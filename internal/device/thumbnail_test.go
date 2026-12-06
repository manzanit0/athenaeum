package device_test

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/manzanit0/athenaeum/internal/azw3"
	"github.com/manzanit0/athenaeum/internal/booktest"
	"github.com/manzanit0/athenaeum/internal/device"
)

// onKindle puts b on the Kindle as an AZW3 and returns its path there. A
// title in a script the built in font lacks leaves the file without a
// cover of its own.
func onKindle(t *testing.T, kindle *device.Kindle, b booktest.Book) string {
	t.Helper()
	dir := t.TempDir()
	epub, packed := filepath.Join(dir, "book.epub"), filepath.Join(dir, "book.azw3")
	if err := os.WriteFile(epub, booktest.EPUB(b), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := azw3.Options{ID: "5d4a7f0c-0000-4000-8000-000000000001"}
	if _, err := azw3.Convert(context.Background(), epub, packed, opts); err != nil {
		t.Fatal(err)
	}
	rel, err := kindle.Put("book.azw3", packed)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// thumbnailOf returns the one thumbnail on the Kindle at dir.
func thumbnailOf(t *testing.T, dir string) []byte {
	t.Helper()
	found, _ := filepath.Glob(filepath.Join(dir, "system", "thumbnails", "thumbnail_*_portrait.jpg"))
	if len(found) != 1 {
		t.Fatalf("thumbnails = %v, want one", found)
	}
	data, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestThumbnailPicture checks which picture a book is shown with: the
// cover the library has, else the one in its file, else the one made for
// it, and nothing when there is none at all.
func TestThumbnailPicture(t *testing.T) {
	var (
		library   = booktest.PNG(color.RGBA{B: 255, A: 255})
		inFile    = booktest.PNG(color.RGBA{R: 255, A: 255})
		generated = booktest.PNG(color.RGBA{G: 255, A: 255})
		// A title the generated cover cannot be written with.
		bare = booktest.Book{Title: "東京", Author: "An Author"}
	)
	want := func(t *testing.T, cover []byte) []byte {
		t.Helper()
		thumb, err := device.EncodeThumbnail(cover)
		if err != nil {
			t.Fatal(err)
		}
		return thumb
	}
	cases := []struct {
		name             string
		book             booktest.Book
		cover, generated []byte
		want             []byte
	}{
		{"the cover of the library comes first", booktest.Book{Title: "Tides", Author: "An Author", Cover: inFile}, library, generated, library},
		{"then the cover in the file", booktest.Book{Title: "Tides", Author: "An Author", Cover: inFile}, nil, generated, inFile},
		{"then the one made for the book", bare, nil, generated, generated},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kindle, dir := newKindle(t)
			if err := os.MkdirAll(filepath.Join(dir, "system"), 0o755); err != nil {
				t.Fatal(err)
			}
			rel := onKindle(t, kindle, c.book)
			if err := kindle.PutThumbnail(rel, c.cover, c.generated); err != nil {
				t.Fatal(err)
			}
			if got := thumbnailOf(t, dir); !bytes.Equal(got, want(t, c.want)) {
				t.Errorf("the thumbnail is not made from the expected picture")
			}
		})
	}

	t.Run("no picture at all leaves no thumbnail", func(t *testing.T) {
		kindle, dir := newKindle(t)
		if err := os.MkdirAll(filepath.Join(dir, "system"), 0o755); err != nil {
			t.Fatal(err)
		}
		rel := onKindle(t, kindle, bare)
		if err := kindle.PutThumbnail(rel, nil, nil); !errors.Is(err, device.ErrNoThumbnail) {
			t.Errorf("error = %v, want ErrNoThumbnail", err)
		}
	})
}
