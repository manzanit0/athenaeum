package restore

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	agentrt "github.com/docker/docker-agent/pkg/runtime"
	"github.com/docker/docker-agent/pkg/tools"

	"github.com/manzanit0/athenaeum/internal/catalogue"
	"github.com/manzanit0/athenaeum/internal/meta"
)

// The names of the tools the model looks the details of a book up with.
const (
	// ToolSearchCatalogues looks the book up in the catalogues.
	ToolSearchCatalogues = "search_catalogues"
	// ToolSuggestDetails hands in what the model found.
	ToolSuggestDetails = "suggest_details"
)

// Which pages of a book say what it is.
const (
	// frontPages is how many pages from the front are shown: the title
	// page and the copyright page are among them.
	frontPages = 8
	// backPages is how many pages from the back are shown: the blurb
	// and the colophon are among them.
	backPages = 4
	// maxDescription is the longest description taken from a page.
	maxDescription = 2000
)

// The details that can be suggested.
const (
	// FieldTitle is the title of the book.
	FieldTitle = "title"
	// FieldAuthors is its authors, separated by commas.
	FieldAuthors = "authors"
	// FieldPublisher is its publisher.
	FieldPublisher = "publisher"
	// FieldPublished is its publication date.
	FieldPublished = "published"
	// FieldLanguage is its language.
	FieldLanguage = "language"
	// FieldISBN is its ISBN.
	FieldISBN = "isbn"
	// FieldDescription is its description.
	FieldDescription = "description"
)

// languageCode matches the code of a language, with what may follow it:
// "en", "eng", "pt-br".
var languageCode = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]+)*$`)

// fields lists the details that can be suggested, in the order they
// are shown.
var fields = []string{FieldTitle, FieldAuthors, FieldPublisher, FieldPublished, FieldLanguage, FieldISBN, FieldDescription}

// edition lists the details that differ from one edition of a work to
// the next, and so are only taken from a record found by the ISBN.
var edition = []string{FieldPublisher, FieldPublished, FieldISBN}

// detailInstruction is what the model is told about looking up the
// details of a book.
const detailInstruction = `You find out what a book is, for the owner of a library whose copy arrived without its details: a file with a poor title, no author, or nothing else written down. Nobody reads what you write in reply, and nobody can answer a question: everything you do, you do by calling tools.

You have three tools.

` + ToolReadPages + ` shows you the pages of the book that say what it is: the first pages, where the title page and the copyright page are, and the last, where a blurb or a colophon may be. A scanned page comes as a picture, a page with text as its lines. Not every book has pages you can be shown.

` + ToolSearchCatalogues + ` looks the book up in Open Library and Google Books. Search by the ISBN when the book prints one: a record found by ISBN describes this very edition. A record found by title and author may be another edition of the same work.

` + ToolSuggestDetails + ` hands in what you found. Call it once, at the end, with one entry for every detail you are sure of.

How to work:

1. Read the pages, when there are any. Look for the title page, the copyright page and any blurb.
2. Search the catalogues: by the ISBN if you found one, otherwise by the title and author as the book itself prints them, or failing that as the book is filed.
3. Check that a record is the same book before you take anything from it: the title and the author must agree with the pages, or with how the book is filed when there are no pages.
4. Call ` + ToolSuggestDetails + `.

What to suggest:

- Only the details asked for in the request. Leave the others alone: the owner filled them in.
- Every detail names where it is from: the page it is printed on, with a word for what kind of page that is ("title page", "copyright page", "back cover"), or the record that holds it. For a detail taken from a record the program uses the words of the record, not yours.
- The pages of the book win over a catalogue. Take the title, the authors and the year from the pages when they print them.
- Publisher, publication date and ISBN are taken from a record only when it was found by the ISBN. From a record found by title and author, take the description at most.
- A description is the blurb the book prints about itself, in its own words, or the description of a record. Never write one yourself, and never shorten or reword one.
- Write titles and names with the capitals grammar asks for, not the capitals of the title page: "The Lead Line", not "THE LEAD LINE". Give authors as "First Last", several separated by commas.
- Give the language as its two-letter code ("en", "es") and the publication date as a year, or a year and month, or a full date.
- Leave out whatever you are not sure of. A detail left out costs the owner nothing; a wrong one has to be found and undone. Never guess.

When you have called ` + ToolSuggestDetails + `, reply with the one word "Done".`

// DetailOptions says which book to look up and how.
type DetailOptions struct {
	// Source is the PDF of the book; empty means the book has no pages
	// that can be shown.
	Source string
	// Model is the language model to work with.
	Model Model
	// Metadata is what is written down about the book now.
	Metadata meta.Metadata
	// ReplaceTitle reports whether the title is not worth keeping, so
	// that a better one may be suggested in its place.
	ReplaceTitle bool
	// Catalogue is where the book is looked up.
	Catalogue *catalogue.Catalogue
	// Limit is the most the work may cost, in dollars; zero means there
	// is no limit.
	Limit float64
}

// Suggestion is a value suggested for one detail of a book.
type Suggestion struct {
	// Field is the detail: one of the Field constants.
	Field string `json:"field"`
	// Value is the suggested value. Several authors are separated by
	// commas.
	Value string `json:"value"`
	// Source says where the value is from, in words for a person.
	Source string `json:"source"`
	// Replaces is the value the book has now, when it has one.
	Replaces string `json:"replaces,omitempty"`
}

// Suggestions is the outcome of looking up the details of a book.
type Suggestions struct {
	// Suggestions lists the values suggested, in the order the details
	// are shown.
	Suggestions []Suggestion `json:"suggestions"`
	// Pages is how many pages of the book were read.
	Pages int `json:"pages"`
	// Found names the catalogues the book was found in.
	Found []string `json:"found"`
	// Model is the model that did the work.
	Model string `json:"model"`
	// Cost is what the work cost, in dollars; zero when the price of
	// the model is not known.
	Cost float64 `json:"cost"`
}

// DetailArgs is one detail the model found.
type DetailArgs struct {
	// Field is the detail.
	Field string `json:"field" jsonschema:"the detail: title, authors, publisher, published, language, isbn or description"`
	// Value is its value.
	Value string `json:"value,omitempty" jsonschema:"the value, for a detail read from a page; leave empty for one taken from a record"`
	// Page is the page the value is printed on.
	Page int `json:"page,omitempty" jsonschema:"the number of the page the value is printed on, for a detail read from a page"`
	// Where says what kind of page that is.
	Where string `json:"where,omitempty" jsonschema:"what kind of page that is, in two or three words: title page, copyright page, back cover"`
	// Record is the record the value is taken from.
	Record string `json:"record,omitempty" jsonschema:"the identifier of the record the value is taken from, as listed by a search"`
}

// SuggestArgs hands in the details the model found.
type SuggestArgs struct {
	// Details lists the details.
	Details []DetailArgs `json:"details" jsonschema:"every detail you are sure of"`
}

// SearchArgs asks for the book to be looked up.
type SearchArgs struct {
	// Title is the title to search for.
	Title string `json:"title,omitempty" jsonschema:"the title of the book"`
	// Author is the author to search for.
	Author string `json:"author,omitempty" jsonschema:"the name of one author"`
	// ISBN is the ISBN to search for.
	ISBN string `json:"isbn,omitempty" jsonschema:"the ISBN the book prints, when it prints one"`
}

// DetailPages returns the pages of a book of the given length that are
// shown to the model, in order: the first few and the last few.
func DetailPages(pages int) []int {
	var out []int
	for page := 1; page <= pages; page++ {
		if page <= frontPages || page > pages-backPages {
			out = append(out, page)
		}
	}
	return out
}

// lookup is one search for the details of a book under way.
type lookup struct {
	// opts says which book to look up and how.
	opts DetailOptions
	// source is the PDF of the book, or nil.
	source *source
	// pages lists the pages that may be shown.
	pages []int
	// stop ends the work with a cause.
	stop context.CancelCauseFunc
	// mu guards the fields below.
	mu sync.Mutex
	// read holds the pages that were shown.
	read map[int]bool
	// records holds the records the searches found, by identifier.
	records map[string]catalogue.Record
	// suggested holds the suggestions handed in, by field.
	suggested map[string]Suggestion
	// cost is what the work has cost, in dollars.
	cost float64
}

// SuggestDetails has the model read the pages of a book that say what
// it is, look it up in the catalogues, and suggest values for the
// details it lacks. Nothing about the book is changed.
func SuggestDetails(ctx context.Context, opts DetailOptions) (*Suggestions, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	l := &lookup{opts: opts, stop: stop, read: map[int]bool{}, records: map[string]catalogue.Record{}, suggested: map[string]Suggestion{}}
	if opts.Source != "" {
		// A PDF that cannot be opened leaves the catalogues to go by.
		if src, err := openSource(opts.Source); err == nil {
			defer src.close()
			l.source = src
			for _, page := range DetailPages(len(src.kinds)) {
				if src.kinds[page-1] == textPage || src.kinds[page-1] == scanPage {
					l.pages = append(l.pages, page)
				}
			}
		}
	}
	wanted := l.wanted()
	if len(wanted) == 0 {
		return nil, errors.New("the book has every detail that can be looked up")
	}
	end := converse(ctx, opts.Model, "Suggest details", detailInstruction, l.prompt(wanted), l.tools(), l.spend)
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return nil, cause
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.suggested) == 0 && end.err != nil {
		return nil, end.err
	}
	out := &Suggestions{Suggestions: []Suggestion{}, Pages: len(l.read), Found: []string{}, Model: opts.Model.ID().Model, Cost: l.cost}
	for _, field := range fields {
		if s, ok := l.suggested[field]; ok {
			out.Suggestions = append(out.Suggestions, s)
		}
	}
	for _, record := range l.records {
		if !slices.Contains(out.Found, record.Source) {
			out.Found = append(out.Found, record.Source)
		}
	}
	slices.Sort(out.Found)
	return out, nil
}

// current returns what the book has for the given detail now.
func (l *lookup) current(field string) string {
	m := l.opts.Metadata
	switch field {
	case FieldTitle:
		return m.Title
	case FieldAuthors:
		return strings.Join(m.Authors, ", ")
	case FieldPublisher:
		return m.Publisher
	case FieldPublished:
		return m.Published
	case FieldLanguage:
		return m.Language
	case FieldISBN:
		return m.ISBN
	}
	return m.Description
}

// wanted lists the details a value may be suggested for: those the
// book lacks, and its title when that is not worth keeping.
func (l *lookup) wanted() []string {
	var out []string
	for _, field := range fields {
		if l.current(field) == "" || (field == FieldTitle && l.opts.ReplaceTitle) {
			out = append(out, field)
		}
	}
	return out
}

// prompt words the request for the model.
func (l *lookup) prompt(wanted []string) string {
	var sb strings.Builder
	m := l.opts.Metadata
	fmt.Fprintf(&sb, "A book is filed as %q", m.Title)
	if len(m.Authors) > 0 {
		fmt.Fprintf(&sb, " by %s", strings.Join(m.Authors, ", "))
	}
	sb.WriteString(".")
	if l.opts.ReplaceTitle {
		sb.WriteString(" That title looks like the name of its file and not like the title of the book.")
	}
	for _, field := range fields {
		if value := l.current(field); value != "" && field != FieldTitle && field != FieldAuthors && field != FieldDescription {
			fmt.Fprintf(&sb, " Its %s is written down as %q.", field, value)
		}
	}
	fmt.Fprintf(&sb, "\n\nThe details asked for: %s.\n\n", strings.Join(wanted, ", "))
	if len(l.pages) > 0 {
		fmt.Fprintf(&sb, "The pages you can be shown: %s, of the %d pages of the book.", list(l.pages), len(l.source.kinds))
	} else {
		sb.WriteString("The book has no pages you can be shown: go by the catalogues, and suggest only what a record of the same title and author holds.")
	}
	return sb.String()
}

// spend counts what one answer of the model cost, and ends the work
// when it has cost more than it may.
func (l *lookup) spend(usage *agentrt.MessageUsage) {
	if usage == nil {
		return
	}
	l.mu.Lock()
	l.cost += costOf(l.opts.Model.ID().Model, usage)
	cost := l.cost
	l.mu.Unlock()
	if l.opts.Limit > 0 && cost > l.opts.Limit {
		l.stop(fmt.Errorf("the search was stopped because it had cost $%.2f, more than the $%.2f it was allowed", cost, l.opts.Limit))
	}
}

// tools returns the tools the model looks the book up with.
func (l *lookup) tools() []tools.Tool {
	kit := []tools.Tool{
		{
			Name:        ToolSearchCatalogues,
			Category:    "details",
			Description: "Looks the book up in Open Library and Google Books, by ISBN or by title and author.",
			Parameters:  tools.MustSchemaFor[SearchArgs](),
			Handler: tools.NewHandler(func(ctx context.Context, args SearchArgs) (*tools.ToolCallResult, error) {
				return l.search(ctx, args), nil
			}),
		},
		{
			Name:     ToolSuggestDetails,
			Category: "details",
			Description: "Hands in the details found, each with the page or the record it is from. " +
				"A detail that does not hold up is turned down with the reason.",
			Parameters: tools.MustSchemaFor[SuggestArgs](),
			Handler: tools.NewHandler(func(_ context.Context, args SuggestArgs) (*tools.ToolCallResult, error) {
				return l.suggest(args), nil
			}),
		},
	}
	if len(l.pages) == 0 {
		return kit
	}
	return append(kit, tools.Tool{
		Name:     ToolReadPages,
		Category: "details",
		Description: "Shows pages of the book: the picture of a scanned page, or the lines of a page that has text. " +
			"At most five pages at a time.",
		Parameters: tools.MustSchemaFor[ReadArgs](),
		Handler: tools.NewHandler(func(_ context.Context, args ReadArgs) (*tools.ToolCallResult, error) {
			return l.readPages(args), nil
		}),
	})
}

// readPages shows the pages asked for.
func (l *lookup) readPages(args ReadArgs) *tools.ToolCallResult {
	if args.To < args.From {
		args.To = args.From
	}
	if args.To-args.From >= maxShown {
		return tools.ResultError(fmt.Sprintf("that is more than %d pages at once: ask for fewer", maxShown))
	}
	result := &tools.ToolCallResult{}
	var sb strings.Builder
	for page := args.From; page <= args.To; page++ {
		if !slices.Contains(l.pages, page) {
			fmt.Fprintf(&sb, "Page %d is not among the pages you can be shown: %s.\n\n", page, list(l.pages))
			continue
		}
		shown, err := l.source.show(page)
		switch {
		case err != nil || shown.kind == unreadablePage || shown.kind == blankPage:
			fmt.Fprintf(&sb, "Page %d has nothing to read.\n\n", page)
			continue
		case shown.kind == textPage:
			fmt.Fprintf(&sb, "Page %d has these lines of text:\n%s\n", page, shown.text)
		default:
			result.Images = append(result.Images, tools.MediaContent{
				Data: base64.StdEncoding.EncodeToString(shown.image), MimeType: shown.mime,
			})
			fmt.Fprintf(&sb, "Page %d is a scan: picture %d of those attached.\n\n", page, len(result.Images))
		}
		l.mu.Lock()
		l.read[page] = true
		l.mu.Unlock()
	}
	result.Output = sb.String()
	return result
}

// search looks the book up and lists what the catalogues hold.
func (l *lookup) search(ctx context.Context, args SearchArgs) *tools.ToolCallResult {
	if strings.TrimSpace(args.Title) == "" && catalogue.CleanISBN(args.ISBN) == "" {
		return tools.ResultError("give a title, or an ISBN with its check digit right, to search for")
	}
	records, failed := l.opts.Catalogue.Search(ctx, catalogue.Query{Title: args.Title, Author: args.Author, ISBN: args.ISBN})
	var sb strings.Builder
	if len(failed) > 0 {
		fmt.Fprintf(&sb, "%s could not be reached.\n\n", strings.Join(failed, " and "))
	}
	if len(records) == 0 {
		sb.WriteString("No record was found.")
		return tools.ResultSuccess(sb.String())
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, record := range records {
		id := fmt.Sprintf("r%d", len(l.records)+1)
		l.records[id] = record
		how := "found by title and author: it may be another edition"
		if record.ByISBN {
			how = "found by ISBN: it is this edition"
		}
		fmt.Fprintf(&sb, "%s | %s | %s\n", id, record.Source, how)
		for _, field := range fields {
			if value := valueOf(record, field); value != "" {
				fmt.Fprintf(&sb, "    %s: %s\n", field, value)
			}
		}
	}
	return tools.ResultSuccess(sb.String())
}

// valueOf returns what a record holds for the given detail.
func valueOf(r catalogue.Record, field string) string {
	switch field {
	case FieldTitle:
		return r.Title
	case FieldAuthors:
		return strings.Join(r.Authors, ", ")
	case FieldPublisher:
		return r.Publisher
	case FieldPublished:
		return r.Published
	case FieldLanguage:
		return r.Language
	case FieldISBN:
		return r.ISBN
	}
	return r.Description
}

// suggest keeps the details that hold up and turns down the rest.
func (l *lookup) suggest(args SuggestArgs) *tools.ToolCallResult {
	l.mu.Lock()
	defer l.mu.Unlock()
	var refused []string
	for _, detail := range args.Details {
		s, err := l.check(detail)
		if err != nil {
			refused = append(refused, fmt.Sprintf("%s: %v", detail.Field, err))
			continue
		}
		l.suggested[s.Field] = s
	}
	if len(refused) > 0 {
		return tools.ResultError(fmt.Sprintf("%d of %d details were kept. These were turned down:\n%s\n"+
			"Hand in again only those you can put right; leave the others out.",
			len(args.Details)-len(refused), len(args.Details), strings.Join(refused, "\n")))
	}
	return tools.ResultSuccess(fmt.Sprintf("All %d details were kept. You are done.", len(args.Details)))
}

// check returns the suggestion a detail makes, or what is wrong with
// it. The caller holds the lock.
func (l *lookup) check(d DetailArgs) (Suggestion, error) {
	field := strings.ToLower(strings.TrimSpace(d.Field))
	if !slices.Contains(fields, field) {
		return Suggestion{}, fmt.Errorf("there is no such detail; the details are %s", strings.Join(fields, ", "))
	}
	now := l.current(field)
	if now != "" && !(field == FieldTitle && l.opts.ReplaceTitle) {
		return Suggestion{}, errors.New("the book has one already, which stays")
	}
	out := Suggestion{Field: field, Value: strings.TrimSpace(d.Value), Replaces: now}
	switch {
	case d.Record != "":
		record, ok := l.records[strings.TrimSpace(d.Record)]
		if !ok {
			return Suggestion{}, fmt.Errorf("there is no record %q", d.Record)
		}
		if slices.Contains(edition, field) && !record.ByISBN {
			return Suggestion{}, errors.New("the record was found by title and author, and may be another edition")
		}
		out.Value = strings.TrimSpace(valueOf(record, field))
		out.Source = record.Source + ", by title and author"
		if record.ByISBN {
			out.Source = record.Source + ", by ISBN"
		}
	case d.Page != 0:
		if !l.read[d.Page] {
			return Suggestion{}, fmt.Errorf("page %d was not shown to you", d.Page)
		}
		out.Source = fmt.Sprintf("Page %d", d.Page)
		if where := strings.Join(strings.Fields(d.Where), " "); where != "" && len(where) <= 40 {
			letters := []rune(where)
			letters[0] = unicode.ToUpper(letters[0])
			out.Source = fmt.Sprintf("%s, page %d", string(letters), d.Page)
		}
	default:
		return Suggestion{}, errors.New("say where it is from: a page or a record")
	}
	if out.Value == "" {
		return Suggestion{}, errors.New("it has no value")
	}
	switch field {
	case FieldISBN:
		isbn := catalogue.CleanISBN(out.Value)
		if isbn == "" {
			return Suggestion{}, errors.New("that is not an ISBN: its length or its check digit is wrong")
		}
		out.Value = isbn
	case FieldPublished:
		date := meta.Date(out.Value)
		if date == "" {
			return Suggestion{}, errors.New("that is not a date: give a year, a year and month, or a full date")
		}
		out.Value = date
	case FieldLanguage:
		out.Value = strings.ToLower(out.Value)
		if !languageCode.MatchString(out.Value) {
			return Suggestion{}, errors.New(`that is not the code of a language: give two letters, such as "en"`)
		}
	case FieldDescription:
		if len([]rune(out.Value)) > maxDescription {
			return Suggestion{}, fmt.Errorf("it is longer than %d characters", maxDescription)
		}
	default:
		out.Value = strings.Join(strings.Fields(out.Value), " ")
	}
	if out.Value == now {
		return Suggestion{}, errors.New("that is what the book has already")
	}
	return out, nil
}
