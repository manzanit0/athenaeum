package fix_test

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/manzanit0/athenaeum/internal/booktest"
	"github.com/manzanit0/athenaeum/internal/fix"
	"github.com/manzanit0/athenaeum/internal/meta"
)

func TestCoverSaysWhatIsWrongWithIt(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small.png")
	if err := os.WriteFile(small, booktest.PNG(color.Black), 0o644); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.jpg")
	if err := os.WriteFile(broken, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"":                             fix.CoverMissing,
		filepath.Join(dir, "gone.jpg"): fix.CoverMissing,
		broken:                         fix.CoverMissing,
		small:                          fix.CoverSmall,
	} {
		if got := fix.Cover(path); got != want {
			t.Errorf("Cover(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestFileNameTitle(t *testing.T) {
	for title, want := range map[string]bool{
		"lead_line_carrow_1974": true,
		"Soundings.pdf":         true,
		"carrow1974leadline":    true,
		"The Lead Line":         false,
		"Middlemarch":           false,
		"1984":                  false,
		"Catch-22":              false,
	} {
		if got := fix.FileNameTitle(title); got != want {
			t.Errorf("FileNameTitle(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestDetailsAreWorthLookingUp(t *testing.T) {
	for _, c := range []struct {
		name string
		m    meta.Metadata
		want bool
	}{
		{"nothing written down", meta.Metadata{Title: "Soundings", Authors: []string{"Hugh Carrow"}}, true},
		{"no author", meta.Metadata{Title: "Soundings", Language: "en"}, true},
		{"a file name for a title", meta.Metadata{Title: "lead_line", Authors: []string{"Hugh Carrow"}, Language: "en"}, true},
		{"a language alone", meta.Metadata{Title: "Soundings", Authors: []string{"Hugh Carrow"}, Language: "en"}, false},
	} {
		if got := fix.Details(c.m); got != c.want {
			t.Errorf("%s: Details = %v, want %v", c.name, got, c.want)
		}
	}
}
