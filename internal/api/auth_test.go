package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/manzanit0/athenaeum/internal/accounts"
	"github.com/manzanit0/athenaeum/internal/home"
)

// chosenPassword is a password long enough to be chosen.
const chosenPassword = "a password long enough"

// person is a browser of its own talking to a host that runs with
// accounts.
type person struct {
	// t is the running test.
	t *testing.T
	// url is the address of the test server.
	url string
	// client keeps the session cookie.
	client *http.Client
}

// accountsEnv is a host under test that runs with accounts.
type accountsEnv struct {
	// t is the running test.
	t *testing.T
	// host is the host under test.
	host *Host
	// url is the address of the test server.
	url string
}

// newAccountsEnv starts a host with accounts on the home folder dir.
func newAccountsEnv(t *testing.T, dir string) *accountsEnv {
	t.Helper()
	accounts.Iterations = 10
	known, err := home.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	people, err := accounts.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	host := &Host{Home: known, Open: openForTest, UI: fstest.MapFS{"index.html": {Data: []byte("shell")}}, Accounts: people}
	host.Start()
	ts := httptest.NewServer(host.Handler())
	t.Cleanup(func() {
		ts.Close()
		host.Close()
	})
	return &accountsEnv{t: t, host: host, url: ts.URL}
}

// visitor returns someone who has not signed in.
func (e *accountsEnv) visitor() *person {
	e.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return &person{t: e.t, url: e.url, client: &http.Client{Jar: jar}}
}

// admin sets the server up and returns its first admin, signed in.
func (e *accountsEnv) admin() *person {
	e.t.Helper()
	admin := e.visitor()
	admin.do("POST", "/api/setup", credentials{Name: "javier", Password: chosenPassword}, http.StatusOK, nil)
	return admin
}

// reader has admin add a reader and returns them signed in with a
// password of their own.
func (e *accountsEnv) reader(admin *person, name string) *person {
	e.t.Helper()
	var made issued
	admin.do("POST", "/api/users", newUser{Name: name, Role: accounts.Reader}, http.StatusCreated, &made)
	reader := e.visitor()
	reader.do("POST", "/api/session", credentials{Name: name, Password: made.Password}, http.StatusOK, nil)
	reader.do("PUT", "/api/account/password", passwordChange{Password: chosenPassword}, http.StatusOK, nil)
	return reader
}

// status sends a request and returns the status and the code of the
// refusal, if any. A request the bare test library cannot answer at all
// has status 0.
func (p *person) status(method, path string, body any) (int, string) {
	p.t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			p.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, p.url+path, &payload)
	if err != nil {
		p.t.Fatal(err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, ""
	}
	defer resp.Body.Close()
	var refusal struct {
		Code string `json:"code"`
	}
	json.NewDecoder(resp.Body).Decode(&refusal)
	return resp.StatusCode, refusal.Code
}

// do sends a request, checks the status and decodes the answer into out.
func (p *person) do(method, path string, body any, status int, out any) {
	p.t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			p.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, p.url+path, &payload)
	if err != nil {
		p.t.Fatal(err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		p.t.Fatalf("%s %s answered %d, want %d", method, path, resp.StatusCode, status)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			p.t.Fatal(err)
		}
	}
}

// request returns the method and a path that match a route's pattern.
func request(pattern string) (string, string) {
	method, path, found := strings.Cut(pattern, " ")
	if !found {
		method, path = "GET", pattern+"nothing"
	}
	fill := strings.NewReplacer("{id}", "1", "{format}", "epub", "{cid}", "x", "{path...}", "x", "{name}", "nobody")
	return method, fill.Replace(path)
}

// TestEveryRouteKnowsItsAudience walks every endpoint as a visitor and
// as a reader: what is for admins is refused to readers, and nothing
// but the few open endpoints answers someone who has not signed in.
func TestEveryRouteKnowsItsAudience(t *testing.T) {
	e := newAccountsEnv(t, t.TempDir())
	admin := e.admin()
	reader := e.reader(admin, "ines")
	visitor := e.visitor()
	routes := append(e.host.table(), (&Server{}).table()...)
	admins := 0
	for _, r := range routes {
		method, path := request(r.pattern)
		status, code := visitor.status(method, path, nil)
		if r.access == forAnyone {
			if status == http.StatusUnauthorized && code == codeSignedOut {
				t.Errorf("%s should answer a visitor", r.pattern)
			}
		} else if status != http.StatusUnauthorized || code != codeSignedOut {
			t.Errorf("%s answered a visitor %d %q", r.pattern, status, code)
		}
		if method == "DELETE" && path == "/api/session" {
			continue
		}
		status, code = reader.status(method, path, nil)
		switch r.access {
		case forAdmins:
			admins++
			if status != http.StatusForbidden || code != codeAdminOnly {
				t.Errorf("%s answered a reader %d %q", r.pattern, status, code)
			}
		default:
			if status == http.StatusForbidden || status == http.StatusUnauthorized {
				t.Errorf("%s refused a reader with %d %q", r.pattern, status, code)
			}
		}
		if method == "DELETE" && path == "/api/account/sessions" {
			reader = e.visitor()
			reader.do("POST", "/api/session", credentials{Name: "ines", Password: chosenPassword}, http.StatusOK, nil)
		}
	}
	if admins < 30 {
		t.Fatalf("only %d endpoints are for admins", admins)
	}
}

func TestFirstVisitorBecomesAdmin(t *testing.T) {
	e := newAccountsEnv(t, t.TempDir())
	visitor := e.visitor()
	var state sessionView
	visitor.do("GET", "/api/session", nil, http.StatusOK, &state)
	if !state.Accounts || !state.Setup || state.User != nil {
		t.Fatalf("unexpected state before setup: %+v", state)
	}
	visitor.do("POST", "/api/setup", credentials{Name: "javier", Password: "short"}, http.StatusBadRequest, nil)
	visitor.do("POST", "/api/setup", credentials{Name: "javier", Password: chosenPassword}, http.StatusOK, &state)
	if state.User == nil || state.User.Role != accounts.Admin {
		t.Fatalf("the first visitor should be an admin: %+v", state)
	}
	visitor.do("GET", "/api/users", nil, http.StatusOK, nil)
	e.visitor().do("POST", "/api/setup", credentials{Name: "mallory", Password: chosenPassword}, http.StatusConflict, nil)
}

func TestTemporaryPasswordOpensOnlyItsReplacement(t *testing.T) {
	e := newAccountsEnv(t, t.TempDir())
	admin := e.admin()
	var made issued
	admin.do("POST", "/api/users", newUser{Name: "Lucia", Role: accounts.Reader}, http.StatusCreated, &made)
	admin.do("POST", "/api/users", newUser{Name: "lucia", Role: accounts.Reader}, http.StatusConflict, nil)
	lucia := e.visitor()
	var state sessionView
	lucia.do("POST", "/api/session", credentials{Name: "lucia", Password: made.Password}, http.StatusOK, &state)
	if state.User == nil || !state.User.Temporary {
		t.Fatalf("the password should be temporary: %+v", state)
	}
	if status, code := lucia.status("GET", "/api/books", nil); status != http.StatusForbidden || code != codePasswordChange {
		t.Fatalf("books with a temporary password: %d %q", status, code)
	}
	lucia.do("PUT", "/api/account/password", passwordChange{Password: "short"}, http.StatusBadRequest, nil)
	lucia.do("PUT", "/api/account/password", passwordChange{Password: made.Password}, http.StatusBadRequest, nil)
	lucia.do("PUT", "/api/account/password", passwordChange{Password: chosenPassword}, http.StatusOK, nil)
	lucia.do("GET", "/api/books", nil, http.StatusOK, nil)
	lucia.do("POST", "/api/books", nil, http.StatusForbidden, nil)
	e.visitor().do("POST", "/api/session", credentials{Name: "lucia", Password: made.Password}, http.StatusUnauthorized, nil)
}

func TestManagingUsers(t *testing.T) {
	e := newAccountsEnv(t, t.TempDir())
	admin := e.admin()
	ines := e.reader(admin, "ines")
	reader, disabled := accounts.Reader, true
	admin.do("PATCH", "/api/users/javier", userChange{Role: &reader}, http.StatusConflict, nil)
	admin.do("DELETE", "/api/users/javier", nil, http.StatusConflict, nil)
	admin.do("PATCH", "/api/users/ines", userChange{Disabled: &disabled}, http.StatusOK, nil)
	if status, code := ines.status("GET", "/api/books", nil); status != http.StatusUnauthorized || code != codeSignedOut {
		t.Fatalf("a disabled reader: %d %q", status, code)
	}
	e.visitor().do("POST", "/api/session", credentials{Name: "ines", Password: chosenPassword}, http.StatusUnauthorized, nil)
	disabled = false
	admin.do("PATCH", "/api/users/ines", userChange{Disabled: &disabled}, http.StatusOK, nil)
	var reset struct {
		Password string `json:"password"`
	}
	admin.do("POST", "/api/users/ines/password", nil, http.StatusOK, &reset)
	e.visitor().do("POST", "/api/session", credentials{Name: "ines", Password: chosenPassword}, http.StatusUnauthorized, nil)
	e.visitor().do("POST", "/api/session", credentials{Name: "ines", Password: reset.Password}, http.StatusOK, nil)
	role := accounts.Admin
	admin.do("PATCH", "/api/users/ines", userChange{Role: &role}, http.StatusOK, nil)
	var users []accounts.User
	admin.do("DELETE", "/api/users/ines", nil, http.StatusOK, &users)
	if len(users) != 1 {
		t.Fatalf("unexpected users after removal: %+v", users)
	}
}

func TestSigningOut(t *testing.T) {
	e := newAccountsEnv(t, t.TempDir())
	admin := e.admin()
	elsewhere := e.visitor()
	elsewhere.do("POST", "/api/session", credentials{Name: "javier", Password: chosenPassword}, http.StatusOK, nil)
	admin.do("DELETE", "/api/session", nil, http.StatusOK, nil)
	admin.do("GET", "/api/books", nil, http.StatusUnauthorized, nil)
	elsewhere.do("GET", "/api/books", nil, http.StatusOK, nil)
	again := e.visitor()
	again.do("POST", "/api/session", credentials{Name: "javier", Password: chosenPassword}, http.StatusOK, nil)
	again.do("DELETE", "/api/account/sessions", nil, http.StatusOK, nil)
	elsewhere.do("GET", "/api/books", nil, http.StatusUnauthorized, nil)
	again.do("GET", "/api/books", nil, http.StatusUnauthorized, nil)
}

func TestRepeatedFailuresAreSlowed(t *testing.T) {
	e := newAccountsEnv(t, t.TempDir())
	e.admin()
	visitor := e.visitor()
	wrong := credentials{Name: "javier", Password: "not the password"}
	for range freeAttempts {
		visitor.do("POST", "/api/session", wrong, http.StatusUnauthorized, nil)
	}
	visitor.do("POST", "/api/session", wrong, http.StatusTooManyRequests, nil)
	visitor.do("POST", "/api/session", credentials{Name: "javier", Password: chosenPassword}, http.StatusTooManyRequests, nil)
}

func TestEverySessionHasItsOwnLibrary(t *testing.T) {
	dir := t.TempDir()
	e := newAccountsEnv(t, dir)
	admin := e.admin()
	ines := e.reader(admin, "ines")
	comics := filepath.Join(t.TempDir(), "comics")
	var view librariesView
	ines.do("POST", "/api/libraries", openRequest{Path: comics, Create: true}, http.StatusForbidden, nil)
	admin.do("POST", "/api/libraries", openRequest{Path: comics, Create: true}, http.StatusOK, &view)
	if view.Current != comics || len(view.Libraries) != 2 {
		t.Fatalf("the admin should look at the new library: %+v", view)
	}
	admin.do("POST", "/api/books", nil, http.StatusBadRequest, nil)
	ines.do("GET", "/api/libraries", nil, http.StatusOK, &view)
	if view.Current != e.host.Home.Dir() || len(view.Libraries) != 2 {
		t.Fatalf("the reader should still look at the default library: %+v", view)
	}
	ines.do("POST", "/api/libraries", openRequest{Path: comics}, http.StatusOK, &view)
	if view.Current != comics {
		t.Fatalf("the reader should look at the library they chose: %+v", view)
	}
	admin.do("POST", "/api/libraries", openRequest{Path: dir}, http.StatusOK, nil)
	admin.do("DELETE", "/api/libraries?path="+comics, nil, http.StatusOK, nil)
	ines.do("GET", "/api/libraries", nil, http.StatusOK, &view)
	if view.Current != e.host.Home.Dir() || len(view.Libraries) != 1 {
		t.Fatalf("a removed library should send its readers back to the default: %+v", view)
	}
	ines.do("GET", "/api/books", nil, http.StatusOK, nil)
}

func TestWithoutAccountsNobodySignsIn(t *testing.T) {
	e := newHostEnv(t, t.TempDir())
	var state sessionView
	e.do("GET", "/api/session", nil, http.StatusOK, &state)
	if state.Accounts || state.Setup || state.User != nil {
		t.Fatalf("unexpected state without accounts: %+v", state)
	}
	e.do("GET", "/api/users", nil, http.StatusNotFound, nil)
	e.do("POST", "/api/setup", credentials{Name: "javier", Password: chosenPassword}, http.StatusNotFound, nil)
	e.do("GET", "/api/jobs", nil, http.StatusOK, nil)
}
