package catalogue

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/url"
	"strings"
)

// OpenLibrary looks books up on openlibrary.org.
type OpenLibrary struct {
	fetcher
	// APIURL is the address of the website.
	APIURL string
}

// NewOpenLibrary returns the source for the real Open Library.
func NewOpenLibrary() *OpenLibrary {
	return &OpenLibrary{fetcher: newFetcher(), APIURL: "https://openlibrary.org"}
}

// Name implements Source.
func (*OpenLibrary) Name() string { return "Open Library" }

// text is a piece of text that Open Library writes either as a string
// or as an object holding one.
type text string

// UnmarshalJSON reads the text in either form.
func (t *text) UnmarshalJSON(data []byte) error {
	var plain string
	if json.Unmarshal(data, &plain) == nil {
		*t = text(plain)
		return nil
	}
	var held struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(data, &held); err != nil {
		return err
	}
	*t = text(held.Value)
	return nil
}

// keyed is a reference to another record of Open Library.
type keyed struct {
	Key string `json:"key"`
}

// edition is an edition as Open Library describes it.
type edition struct {
	Title       string   `json:"title"`
	Subtitle    string   `json:"subtitle"`
	Publishers  []string `json:"publishers"`
	PublishDate string   `json:"publish_date"`
	Description text     `json:"description"`
	Languages   []keyed  `json:"languages"`
	Works       []keyed  `json:"works"`
	Authors     []keyed  `json:"authors"`
}

// Look implements Source. The edition with the ISBN comes first, then
// the works that a search for the title and author finds.
func (o *OpenLibrary) Look(ctx context.Context, q Query) ([]Record, error) {
	if q.ISBN != "" {
		record, err := o.byISBN(ctx, q.ISBN)
		if err != nil || record != nil {
			if record == nil {
				return nil, err
			}
			return []Record{*record}, nil
		}
	}
	if q.Title == "" {
		return nil, nil
	}
	return o.byTitle(ctx, q)
}

// byISBN returns the edition with the given ISBN, or nil.
func (o *OpenLibrary) byISBN(ctx context.Context, isbn string) (*Record, error) {
	var e edition
	if ok, err := o.getJSON(ctx, fmt.Sprintf("%s/isbn/%s.json", o.APIURL, isbn), &e); err != nil || !ok {
		return nil, err
	}
	record := &Record{
		Source: o.Name(), ByISBN: true, Title: e.Title, ISBN: isbn,
		Published: e.PublishDate, Description: string(e.Description),
	}
	if e.Subtitle != "" {
		record.Title += ": " + e.Subtitle
	}
	if len(e.Publishers) > 0 {
		record.Publisher = e.Publishers[0]
	}
	if len(e.Languages) > 0 {
		record.Language = strings.TrimPrefix(e.Languages[0].Key, "/languages/")
	}
	for _, author := range e.Authors {
		var named struct {
			Name string `json:"name"`
		}
		// A name that cannot be fetched is left out rather than failing the record.
		if ok, err := o.getJSON(ctx, o.APIURL+author.Key+".json", &named); err == nil && ok && named.Name != "" {
			record.Authors = append(record.Authors, named.Name)
		}
	}
	if record.Description == "" && len(e.Works) > 0 {
		record.Description = o.describe(ctx, e.Works[0].Key)
	}
	return record, nil
}

// describe returns the description of the work with the given key, or
// nothing when it has none or cannot be asked.
func (o *OpenLibrary) describe(ctx context.Context, key string) string {
	var work struct {
		Description text `json:"description"`
	}
	if ok, err := o.getJSON(ctx, o.APIURL+key+".json", &work); err != nil || !ok {
		return ""
	}
	return string(work.Description)
}

// byTitle returns the works matching the title and author.
func (o *OpenLibrary) byTitle(ctx context.Context, q Query) ([]Record, error) {
	params := url.Values{"title": {q.Title}, "limit": {fmt.Sprint(perSource)}, "fields": {"key,title,author_name,language,first_publish_year"}}
	if q.Author != "" {
		params.Set("author", q.Author)
	}
	var answer struct {
		Docs []struct {
			Key      string   `json:"key"`
			Title    string   `json:"title"`
			Authors  []string `json:"author_name"`
			Language []string `json:"language"`
			First    int      `json:"first_publish_year"`
		} `json:"docs"`
	}
	if _, err := o.getJSON(ctx, o.APIURL+"/search.json?"+params.Encode(), &answer); err != nil {
		return nil, err
	}
	var records []Record
	for _, doc := range answer.Docs {
		record := Record{Source: o.Name(), Title: doc.Title, Authors: doc.Authors}
		// A work in several languages does not say which this book is in.
		if len(doc.Language) == 1 {
			record.Language = doc.Language[0]
		}
		// A work has no date of its own but the year it first came out.
		if doc.First > 0 {
			record.Published, record.First = fmt.Sprint(doc.First), true
		}
		if doc.Key != "" {
			record.Description = o.describe(ctx, doc.Key)
		}
		records = append(records, record)
	}
	return records, nil
}

// GoogleBooks looks books up through the Atom feed of Google Books,
// which needs no key.
type GoogleBooks struct {
	fetcher
	// FeedURL is the address of the website that serves the feed.
	FeedURL string
}

// NewGoogleBooks returns the source for the real Google Books.
func NewGoogleBooks() *GoogleBooks {
	return &GoogleBooks{fetcher: newFetcher(), FeedURL: "https://www.google.com"}
}

// Name implements Source.
func (*GoogleBooks) Name() string { return "Google Books" }

// volumes is the part of the Atom feed of Google Books that is read.
type volumes struct {
	Entries []struct {
		Titles      []string `xml:"http://purl.org/dc/terms title"`
		Creators    []string `xml:"http://purl.org/dc/terms creator"`
		Publisher   string   `xml:"http://purl.org/dc/terms publisher"`
		Date        string   `xml:"http://purl.org/dc/terms date"`
		Language    string   `xml:"http://purl.org/dc/terms language"`
		Description string   `xml:"http://purl.org/dc/terms description"`
		Identifiers []string `xml:"http://purl.org/dc/terms identifier"`
	} `xml:"entry"`
}

// Look implements Source.
func (g *GoogleBooks) Look(ctx context.Context, q Query) ([]Record, error) {
	terms := "intitle:" + q.Title
	if q.Author != "" && q.Title != "" {
		terms += " inauthor:" + q.Author
	}
	if q.ISBN != "" {
		terms = "isbn:" + q.ISBN
	}
	params := url.Values{"q": {terms}, "max-results": {fmt.Sprint(perSource)}}
	raw, err := g.get(ctx, g.FeedURL+"/books/feeds/volumes?"+params.Encode())
	if err != nil || raw == nil {
		return nil, err
	}
	var answer volumes
	if err := xml.Unmarshal(raw, &answer); err != nil {
		return nil, fmt.Errorf("the answer of Google Books could not be read: %w", err)
	}
	var records []Record
	for _, entry := range answer.Entries {
		record := Record{
			Source: g.Name(), ByISBN: q.ISBN != "", Title: strings.Join(entry.Titles, ": "), Authors: entry.Creators,
			Publisher: entry.Publisher, Published: entry.Date, Language: entry.Language,
			Description: strings.TrimSpace(entry.Description),
		}
		for _, id := range entry.Identifiers {
			if isbn := CleanISBN(strings.TrimPrefix(id, "ISBN:")); strings.HasPrefix(id, "ISBN:") && len(isbn) >= len(record.ISBN) {
				record.ISBN = isbn
			}
		}
		if record.Title != "" {
			records = append(records, record)
		}
	}
	return records, nil
}
