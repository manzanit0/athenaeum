// Package web reads pages of the public internet for the language
// model, which looks there for the details of a book that neither the
// book nor the catalogues give.
package web

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// What reading a page is held to.
const (
	// readTimeout is how long a page may take to arrive.
	readTimeout = 20 * time.Second
	// maxBody is the most of a page that is fetched, in bytes.
	maxBody = 2 << 20
	// MaxText is the most of the text of a page that is kept, in
	// characters.
	MaxText = 12000
	// maxRedirects is how many times a page may send the reader on.
	maxRedirects = 5
	// agent is what the reader calls itself to the websites.
	agent = "athenaeum/1.0 (a personal book library)"
)

// Hit is one result of a search of the web.
type Hit struct {
	// Title is the title of the page.
	Title string
	// URL is its address.
	URL string
}

// Page is a page of the web as a reader sees it.
type Page struct {
	// URL is the address the page was read from, after any redirect.
	URL string
	// Title is the title of the page.
	Title string
	// Text is what the page says, one line for every paragraph or
	// heading, cut off after MaxText characters.
	Text string
}

// Research is the web as the language model uses it.
type Research interface {
	// Search returns the pages a search engine finds for query, and
	// what the search cost in dollars.
	Search(ctx context.Context, query string) ([]Hit, float64, error)
	// Read returns the page at the given address.
	Read(ctx context.Context, address string) (Page, error)
}

// Host returns the name of the website an address belongs to, without
// a leading "www.".
func Host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// The parts of an HTML document that are not its text.
var (
	// unseen matches what a reader of the document never sees.
	unseen = regexp.MustCompile(`(?is)<(head|script|style|noscript|svg)\b.*?</(head|script|style|noscript|svg)>|<!--.*?-->`)
	// lineEnd matches the tags that end a line of text.
	lineEnd = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|h[1-6]|li|tr|td|th|dt|dd|title|section|blockquote)>`)
	// tag matches any tag, and one cut off where the document was.
	tag = regexp.MustCompile(`(?s)<[^>]*(>|$)`)
	// spaces matches a run of white space.
	spaces = regexp.MustCompile(`\s+`)
	// heading matches the title of the document.
	heading = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// text returns the text a reader sees of an HTML document, one line
// for every paragraph or heading.
func text(markup string) string {
	// A line of the source is not a line of the page.
	markup = spaces.ReplaceAllString(unseen.ReplaceAllString(markup, ""), " ")
	markup = lineEnd.ReplaceAllString(markup, "\n")
	var lines []string
	for _, line := range strings.Split(html.UnescapeString(tag.ReplaceAllString(markup, "")), "\n") {
		if line = strings.TrimSpace(spaces.ReplaceAllString(line, " ")); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// Reader fetches pages of the public internet. It refuses addresses
// that are not on it: what the model asks for comes from pages anybody
// can write, and must not reach the network the library runs in.
type Reader struct {
	// local reports whether an address of the network may be read
	// though it is not public; nil means none may.
	local func(net.IP) bool
}

// public reports whether ip is an address of the public internet.
func public(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast())
}

// client returns an HTTP client that connects to public addresses
// only, whatever name they were reached by.
func (r Reader) client() *http.Client {
	dialer := &net.Dialer{
		Timeout: readTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil || !(public(ip) || (r.local != nil && r.local(ip))) {
				return fmt.Errorf("%s is not an address of the public internet", host)
			}
			return nil
		},
	}
	return &http.Client{
		Timeout:   readTimeout,
		Transport: &http.Transport{DialContext: dialer.DialContext, Proxy: nil},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("the page sends its readers on too many times")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("the page sends its readers somewhere that is not a web page")
			}
			return nil
		},
	}
}

// Read returns the page at the given address.
func (r Reader) Read(ctx context.Context, address string) (Page, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return Page{}, errors.New("that is not the address of a web page")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Accept", "text/html, text/plain;q=0.8")
	resp, err := r.client().Do(req)
	if err != nil {
		return Page{}, fmt.Errorf("the page could not be reached: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("the website answered %s", resp.Status)
	}
	kind := strings.ToLower(resp.Header.Get("Content-Type"))
	if kind != "" && !strings.Contains(kind, "html") && !strings.HasPrefix(kind, "text/plain") {
		return Page{}, errors.New("that address holds a file, not a page to read")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return Page{}, fmt.Errorf("the page could not be read: %w", err)
	}
	page := Page{URL: resp.Request.URL.String(), Text: string(body)}
	if !strings.HasPrefix(kind, "text/plain") {
		if match := heading.FindStringSubmatch(page.Text); match != nil {
			page.Title = text(match[1])
		}
		page.Text = text(page.Text)
	}
	if letters := []rune(page.Text); len(letters) > MaxText {
		page.Text = string(letters[:MaxText])
	}
	if page.Text == "" {
		return Page{}, errors.New("the page has no text to read")
	}
	return page, nil
}
