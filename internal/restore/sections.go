package restore

import (
	"fmt"
	"html"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/manzanit0/athenaeum/internal/preview"
)

// maxSectionText is the most text, in characters, shown of one section
// of an EPUB: the pages that say what a book is are short, and a
// chapter that stands among them is cut off here.
const maxSectionText = 4000

// pages is a book whose pages can be shown to the model.
type pages interface {
	// count returns how many pages the book has.
	count() int
	// readable reports whether the page with the given number, counted
	// from one, has anything to show.
	readable(page int) bool
	// show returns the page with the given number the way the model
	// gets to see it.
	show(page int) (shown, error)
	// close releases the book.
	close() error
}

// count returns how many pages the PDF has.
func (s *source) count() int {
	return len(s.kinds)
}

// readable reports whether the page of the PDF with the given number
// has text or is a scan.
func (s *source) readable(page int) bool {
	return s.kinds[page-1] == textPage || s.kinds[page-1] == scanPage
}

// sections is an EPUB whose documents, in reading order, stand in for
// pages: the title page and the copyright page are among the first.
type sections struct {
	// path is where the EPUB is.
	path string
	// hrefs holds the path of every document inside the EPUB.
	hrefs []string
}

// openPages opens the book at path for its pages to be shown: an EPUB
// by its documents, anything else as a PDF.
func openPages(path string) (pages, error) {
	if !strings.HasSuffix(strings.ToLower(path), ".epub") {
		return openSource(path)
	}
	outline, err := preview.ReadOutline(path)
	if err != nil {
		return nil, err
	}
	out := &sections{path: path}
	for _, section := range outline.Sections {
		out.hrefs = append(out.hrefs, section.Href)
	}
	return out, nil
}

// PageCount returns how many pages of the book at path can be counted:
// the pages of a PDF, the documents of an EPUB.
func PageCount(path string) (int, error) {
	book, err := openPages(path)
	if err != nil {
		return 0, err
	}
	defer book.close()
	return book.count(), nil
}

// count returns how many documents the EPUB has.
func (s *sections) count() int {
	return len(s.hrefs)
}

// readable reports that every document of an EPUB may hold text.
func (s *sections) readable(int) bool {
	return true
}

// close does nothing: the EPUB is opened anew for every document.
func (s *sections) close() error {
	return nil
}

// show returns the text of the document with the given number.
func (s *sections) show(number int) (shown, error) {
	name, err := url.PathUnescape(s.hrefs[number-1])
	if err != nil {
		return shown{}, err
	}
	file, err := preview.OpenFile(s.path, name)
	if err != nil {
		return shown{}, err
	}
	defer file.Close()
	// Markup takes several times the room of the text it holds.
	data, err := io.ReadAll(io.LimitReader(file, 40*maxSectionText))
	if err != nil {
		return shown{}, err
	}
	text := markupText(string(data))
	if text == "" {
		return shown{kind: blankPage}, nil
	}
	if letters := []rune(text); len(letters) > maxSectionText {
		text = fmt.Sprintf("%s\n(the rest of this section is left out)", string(letters[:maxSectionText]))
	}
	return shown{kind: textPage, text: text + "\n"}, nil
}

// Patterns that turn the markup of a document into its text.
var (
	// unseen matches what a reader of the document never sees.
	unseen = regexp.MustCompile(`(?is)<(head|script|style)\b.*?</(head|script|style)>|<!--.*?-->`)
	// lineEnd matches the tags that end a line of text.
	lineEnd = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|h[1-6]|li|tr|title|section|blockquote)>`)
	// tag matches any tag, and one cut off where the document was.
	tag = regexp.MustCompile(`(?s)<[^>]*(>|$)`)
)

// markupText returns the text a reader sees of an HTML document, one
// line for every paragraph or heading.
func markupText(markup string) string {
	markup = unseen.ReplaceAllString(markup, "")
	markup = lineEnd.ReplaceAllString(markup, "\n")
	var lines []string
	for _, line := range strings.Split(html.UnescapeString(tag.ReplaceAllString(markup, "")), "\n") {
		if line = strings.TrimSpace(spaces.ReplaceAllString(line, " ")); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
