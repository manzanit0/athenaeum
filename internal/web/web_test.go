package web

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadReturnsTheTextOfAPage(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/moved":
			http.Redirect(w, r, "/book", http.StatusFound)
		case "/file":
			w.Header().Set("Content-Type", "application/pdf")
		case "/gone":
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<html><head><title>The Quiet Tide &amp; Other Soundings</title><style>p{}</style></head>
<body><script>track()</script><h1>The Quiet Tide</h1><p>Published by <b>Saltmarsh
Books</b> in 1981.</p></body></html>`))
		}
	}))
	defer site.Close()
	reader := Reader{local: func(ip net.IP) bool { return ip.IsLoopback() }}

	page, err := reader.Read(context.Background(), site.URL+"/moved")
	if err != nil {
		t.Fatal(err)
	}
	if page.Title != "The Quiet Tide & Other Soundings" || page.Text != "The Quiet Tide\nPublished by Saltmarsh Books in 1981." {
		t.Errorf("page = %+v", page)
	}
	if !strings.HasSuffix(page.URL, "/book") {
		t.Errorf("the page was read from %q, want where it was moved to", page.URL)
	}
	for _, path := range []string{"/file", "/gone"} {
		if _, err := reader.Read(context.Background(), site.URL+path); err == nil {
			t.Errorf("%s was read", path)
		}
	}
}

func TestReadRefusesWhatIsNotThePublicInternet(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("secrets of the house"))
	}))
	defer site.Close()
	for _, address := range []string{site.URL, "http://localhost/", "http://169.254.169.254/latest", "file:///etc/passwd", "ftp://example.com/", "notes"} {
		if page, err := (Reader{}).Read(context.Background(), address); err == nil {
			t.Errorf("%s was read: %+v", address, page)
		}
	}
}

func TestHostNamesTheWebsite(t *testing.T) {
	if got := Host("https://www.Example.org/books/1?x=2"); got != "example.org" {
		t.Errorf("Host = %q", got)
	}
}
