// Package fix says what a book is missing: a cover worth showing, the
// details that say what it is, or a file an e-reader opens. The checks
// are plain code and cost nothing to run.
package fix

import (
	"image"
	_ "image/gif"  // registers the GIF decoder
	_ "image/jpeg" // registers the JPEG decoder
	_ "image/png"  // registers the PNG decoder
	"os"
	"regexp"
	"strings"
	"unicode"

	_ "golang.org/x/image/webp" // registers the WebP decoder

	"github.com/manzanit0/athenaeum/internal/meta"
)

// What is wrong with a cover.
const (
	// CoverMissing is a book without a cover, or with one that cannot
	// be opened.
	CoverMissing = "missing"
	// CoverSmall is a cover too small to show well, or wider than it
	// is tall.
	CoverSmall = "small"
)

// minCoverSide is the shorter side, in pixels, below which a cover
// looks blurred on a shelf.
const minCoverSide = 300

// extension matches the ending of the name of an ebook file.
var extension = regexp.MustCompile(`(?i)\.(pdf|epub|mobi|azw3?|docx?|txt|rtf|fb2|djvu)$`)

// Cover says what is wrong with the cover image at path, or nothing.
// An empty path is a book without a cover.
func Cover(path string) string {
	if path == "" {
		return CoverMissing
	}
	file, err := os.Open(path)
	if err != nil {
		return CoverMissing
	}
	defer file.Close()
	cfg, _, err := image.DecodeConfig(file)
	switch {
	case err != nil:
		return CoverMissing
	case min(cfg.Width, cfg.Height) < minCoverSide || cfg.Width > cfg.Height:
		return CoverSmall
	}
	return ""
}

// FileNameTitle reports whether title looks like the name of a file
// and not like the title of a book: it has underscores or the ending
// of a file, or is one unbroken word of letters and digits.
func FileNameTitle(title string) bool {
	title = strings.TrimSpace(title)
	if strings.Contains(title, "_") || extension.MatchString(title) {
		return true
	}
	if strings.ContainsFunc(title, unicode.IsSpace) {
		return false
	}
	letters, digits := false, false
	for _, r := range title {
		letters = letters || unicode.IsLetter(r)
		digits = digits || unicode.IsDigit(r)
	}
	return letters && digits && len(title) > 8
}

// Details reports whether the details of a book are worth looking up:
// it has no author, its title looks like a file name, or nothing else
// is written down about it.
func Details(m meta.Metadata) bool {
	if len(m.Authors) == 0 || FileNameTitle(m.Title) {
		return true
	}
	return m.Description == "" && m.Publisher == "" && m.Published == "" && m.Language == "" && m.ISBN == ""
}
