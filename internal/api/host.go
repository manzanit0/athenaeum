package api

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/manzanit0/athenaeum/internal/accounts"
	"github.com/manzanit0/athenaeum/internal/home"
)

// Codes that tell the interface what kind of refusal an error is.
const (
	// codeNoLibrary marks a request that needs a library when none is open.
	codeNoLibrary = "no_library"
	// codeBusy marks a change of library refused because a job is running.
	codeBusy = "busy"
)

// States of a library in the list.
const (
	// stateOpen is the library being served.
	stateOpen = "open"
	// stateClosed is a library whose folder is there and is not open.
	stateClosed = "closed"
	// stateMissing is a library whose folder cannot be found.
	stateMissing = "missing"
)

// defaultName is what the library in the home folder is called. Its
// folder was not chosen by the reader, so the folder's name says little.
const defaultName = "Default library"

// errBusy is returned when changing library would cut a job short and
// the request did not ask for that.
var errBusy = errors.New("something is still running in the open library")

// errAdminOnly is returned when a reader asks for a library the server
// does not know yet.
var errAdminOnly = errors.New("only an admin can add a library")

// refusal is an error worded for the reader: the reason a folder
// cannot be opened as a library.
type refusal string

// Error returns the reason.
func (r refusal) Error() string {
	return string(r)
}

// Host serves the web interface, the list of libraries and the API of
// the library that is open. Without accounts one library is open at a
// time; the host moves from one to another without the process
// restarting, and runs with none when the one it should open cannot be.
// With accounts every session looks at a library of its own choosing:
// the host opens each as it is asked for and keeps it open, so that one
// person changing library changes nothing for the others.
type Host struct {
	// Home remembers the libraries and which one to open.
	Home *home.Home
	// Open builds the server of the library in a folder that exists and
	// returns, with it, what lets go of the library's files.
	Open func(dir string) (*Server, func(), error)
	// UI is the built web interface.
	UI fs.FS
	// Accounts holds the people who may sign in. Nil runs the server
	// without accounts: nobody signs in and everybody may do everything.
	Accounts *accounts.Store
	// throttle slows repeated failed sign-ins down.
	throttle throttle
	// switching lets one change of library happen at a time.
	switching sync.Mutex
	// mu guards current and problem. Requests to the open library hold
	// it for reading, so a change of library waits for them to finish.
	mu sync.RWMutex
	// current is the open library, or nil when there is none. With
	// accounts it is the one a session looks at until it chooses another.
	current *openLibrary
	// others holds the other libraries sessions look at, by folder.
	others map[string]*openLibrary
	// problem says why no library is open, when one should be.
	problem *Problem
}

// openLibrary is a library being served.
type openLibrary struct {
	// path is the library's folder.
	path string
	// server holds the library's handlers and background jobs.
	server *Server
	// handler answers the library's API requests.
	handler http.Handler
	// release lets go of the library's files.
	release func()
}

// close ends the library's jobs and lets go of its files.
func (l *openLibrary) close() {
	l.server.Stop()
	l.release()
}

// Problem says why no library is open.
type Problem struct {
	// Path is the folder of the library that could not be opened.
	Path string `json:"path"`
	// Missing reports whether the folder could not be found, which is
	// what an unplugged drive looks like.
	Missing bool `json:"missing"`
	// Detail is the reason in words.
	Detail string `json:"detail"`
}

// libraryView is a known library as the API shows it.
type libraryView struct {
	// Path is the library's folder.
	Path string `json:"path"`
	// Name is the name of that folder, or defaultName for the home.
	Name string `json:"name"`
	// State is open, closed or missing.
	State string `json:"state"`
}

// librariesView is the answer to every request about the libraries.
type librariesView struct {
	// Home is the folder of the default library.
	Home string `json:"home"`
	// Current is the folder of the open library, or empty for none.
	Current string `json:"current"`
	// Problem says why no library is open, when one should be.
	Problem *Problem `json:"problem,omitempty"`
	// Libraries lists the known libraries, oldest first.
	Libraries []libraryView `json:"libraries"`
}

// openRequest asks for the library in a folder to be opened.
type openRequest struct {
	// Path is the folder, as typed.
	Path string `json:"path"`
	// Create allows a library to be started in a folder that holds
	// other files, or that does not exist yet.
	Create bool `json:"create"`
	// Force allows a job running in the open library to be cut short.
	Force bool `json:"force"`
}

// Start opens the library the home names. When it cannot be opened the
// host keeps running without a library and remembers why; a folder that
// has gone missing is not created again, so that an unplugged drive
// does not turn into an empty library.
func (h *Host) Start() {
	path := h.Home.Current()
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		h.problem = &Problem{Path: path, Missing: true, Detail: "the folder cannot be found"}
		return
	}
	opened, err := h.open(path)
	if err != nil {
		h.problem = &Problem{Path: path, Detail: err.Error()}
		return
	}
	h.current = opened
}

// Close ends the open library's jobs and lets go of its files.
func (h *Host) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.current != nil {
		h.current.close()
		h.current = nil
	}
	for path, other := range h.others {
		other.close()
		delete(h.others, path)
	}
}

// table lists the endpoints that do not belong to one library, with
// who may call each. Those about accounts exist only on a server that
// runs with them.
func (h *Host) table() []route {
	routes := []route{
		{forAnyone, "GET /api/health", h.health},
		{forAnyone, "GET /api/session", h.session},
		{forReaders, "GET /api/libraries", h.list},
		{forReaders, "POST /api/libraries", h.change},
		{forAdmins, "DELETE /api/libraries", h.forget},
		{forAdmins, "GET /api/libraries/check", h.check},
		{forAdmins, "GET /api/libraries/folders", h.folders},
		{forReaders, "/api/", h.library},
	}
	if h.Accounts == nil {
		return routes
	}
	return append(routes,
		route{forAnyone, "POST /api/setup", h.setUp},
		route{forAnyone, "POST /api/session", h.signIn},
		route{forAnyone, "DELETE /api/session", h.signOut},
		route{forReaders, "PUT /api/account/password", h.changePassword},
		route{forReaders, "DELETE /api/account/sessions", h.signOutEverywhere},
		route{forAdmins, "GET /api/users", h.listUsers},
		route{forAdmins, "POST /api/users", h.addUser},
		route{forAdmins, "PATCH /api/users/{name}", h.changeUser},
		route{forAdmins, "POST /api/users/{name}/password", h.resetUser},
		route{forAdmins, "DELETE /api/users/{name}", h.removeUser},
	)
}

// Handler returns the HTTP handler serving the web interface, the
// libraries and the open library's API. With accounts, the API answers
// only to someone signed in.
func (h *Host) Handler() http.Handler {
	mux := http.NewServeMux()
	mount(mux, h.table())
	mux.Handle("/", serveUI(h.UI))
	if h.Accounts == nil {
		return logRequests(mux)
	}
	return logRequests(h.gate(mux))
}

// health reports that the server is running, with or without a library.
func (h *Host) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// library hands a request to the library it looks at, or says there is
// none.
func (h *Host) library(w http.ResponseWriter, r *http.Request) {
	path := h.chosen(identityOf(r))
	if path != "" {
		if err := h.ensure(path); err != nil {
			writeCoded(w, http.StatusServiceUnavailable, codeNoLibrary, "the library could not be opened: "+err.Error())
			return
		}
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	library := h.current
	if path != "" && (library == nil || library.path != path) {
		library = h.others[path]
	}
	if library == nil {
		writeCoded(w, http.StatusServiceUnavailable, codeNoLibrary, "no library is open")
		return
	}
	library.handler.ServeHTTP(w, r)
}

// chosen returns the folder of the library a session chose to look at,
// or an empty string when it looks at the default one: because there
// are no accounts, because it never chose, or because the library it
// chose has since been removed from the list.
func (h *Host) chosen(id *identity) string {
	if id == nil || id.library == "" || !slices.Contains(h.Home.Libraries(), id.library) {
		return ""
	}
	return id.library
}

// looking returns the folder of the library a request looks at, or an
// empty string for none.
func (h *Host) looking(r *http.Request) string {
	if path := h.chosen(identityOf(r)); path != "" {
		return path
	}
	return h.openPath()
}

// isOpen reports whether the library in path is open.
func (h *Host) isOpen(path string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return (h.current != nil && h.current.path == path) || h.others[path] != nil
}

// ensure opens the library in path beside the ones that are open,
// unless it is open already.
func (h *Host) ensure(path string) error {
	if h.isOpen(path) {
		return nil
	}
	h.switching.Lock()
	defer h.switching.Unlock()
	if h.isOpen(path) {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New("the folder cannot be found")
	}
	opened, err := h.open(path)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.others == nil {
		h.others = map[string]*openLibrary{}
	}
	h.others[path] = opened
	return nil
}

// choose makes a session look at the library in the folder a request
// names, and returns that folder. Nothing changes for anybody else.
// Readers choose among the known libraries; an admin can also name a
// folder that is new to the server, as without accounts.
func (h *Host) choose(id *identity, req openRequest) (string, error) {
	check := home.Inspect(req.Path)
	known := slices.Contains(h.Home.Libraries(), check.Path)
	if !known {
		if id.user.Role != accounts.Admin {
			return "", errAdminOnly
		}
		if err := allowed(check, req.Create); err != nil {
			return "", err
		}
		if check.Kind == home.KindNew {
			if err := os.Mkdir(check.Path, 0o755); err != nil {
				return "", err
			}
		}
	}
	if err := h.ensure(check.Path); err != nil {
		return "", refusal("the library could not be opened: " + err.Error())
	}
	if !known {
		if err := h.Home.Add(check.Path); err != nil {
			return "", err
		}
	}
	return check.Path, h.Accounts.SetLibrary(id.token, check.Path)
}

// list returns the known libraries and which one the request looks at.
func (h *Host) list(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.view(h.looking(r)))
}

// check says what is at a typed path, without changing anything.
func (h *Host) check(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, home.Inspect(r.URL.Query().Get("path")))
}

// folders suggests the folders a typed path could go on to name.
func (h *Host) folders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, home.Suggest(r.URL.Query().Get("path")))
}

// change opens the library in the folder the request names and closes
// the one that was open.
func (h *Host) change(w http.ResponseWriter, r *http.Request) {
	var req openRequest
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	var err error
	path := ""
	if id := identityOf(r); id != nil {
		path, err = h.choose(id, req)
	} else if err = h.Switch(req.Path, req.Create, req.Force); err == nil {
		path = h.openPath()
	}
	var refused refusal
	switch {
	case errors.Is(err, errBusy):
		writeCoded(w, http.StatusConflict, codeBusy, err.Error())
	case errors.Is(err, errAdminOnly):
		writeCoded(w, http.StatusForbidden, codeAdminOnly, err.Error())
	case errors.As(err, &refused):
		writeError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, http.StatusOK, h.view(path))
	}
}

// forget removes a library from the list and leaves its folder alone.
func (h *Host) forget(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	h.switching.Lock()
	defer h.switching.Unlock()
	if h.openPath() == path || h.looking(r) == path {
		writeError(w, http.StatusConflict, home.ErrOpen.Error())
		return
	}
	if err := h.letGo(path); err != nil {
		writeCoded(w, http.StatusConflict, codeBusy, err.Error())
		return
	}
	if err := h.Home.Forget(path); err != nil {
		fail(w, err)
		return
	}
	h.forgetProblem(path)
	writeJSON(w, http.StatusOK, h.view(h.looking(r)))
}

// letGo closes the library in path when it was opened beside the
// default one for a session that looked at it. Those sessions go back
// to the default library. It refuses while a job runs there.
func (h *Host) letGo(path string) error {
	h.mu.Lock()
	other := h.others[path]
	if other != nil && other.server.Busy() {
		h.mu.Unlock()
		return errBusy
	}
	delete(h.others, path)
	h.mu.Unlock()
	if other != nil {
		other.close()
	}
	return nil
}

// Switch opens the library in the folder at a typed path and closes the
// one that was open. The new library is opened first, so a folder that
// will not open leaves the previous library in place. With create, a
// library is started in a folder that holds other files or does not
// exist yet; with force, a job running in the open library is cut short.
func (h *Host) Switch(typed string, create, force bool) error {
	h.switching.Lock()
	defer h.switching.Unlock()
	check := home.Inspect(typed)
	if err := allowed(check, create); err != nil {
		return err
	}
	previous := h.snapshot()
	if previous != nil && previous.path == check.Path {
		return nil
	}
	if previous != nil && previous.server.Busy() && !force {
		return errBusy
	}
	if check.Kind == home.KindNew {
		if err := os.Mkdir(check.Path, 0o755); err != nil {
			return err
		}
	}
	opened, err := h.open(check.Path)
	if err != nil {
		return fmt.Errorf("the library could not be opened: %w", err)
	}
	h.mu.Lock()
	h.current, h.problem = opened, nil
	h.mu.Unlock()
	if previous != nil {
		previous.close()
	}
	return h.Home.Use(check.Path)
}

// allowed reports whether a library may be opened at what check found.
// A folder that holds a library, or nothing, always may; one that holds
// other files, or does not exist yet, only when the request asks for a
// library to be created.
func allowed(check home.Check, create bool) error {
	switch check.Kind {
	case home.KindLibrary, home.KindEmpty:
		return nil
	case home.KindOther:
		if create {
			return nil
		}
		return refusal("the folder holds no library")
	case home.KindNew:
		if create {
			return nil
		}
	}
	if _, err := os.Stat(check.Path); err != nil && !create {
		return refusal("the folder cannot be found")
	}
	return refusal(check.Detail)
}

// open builds the server of the library in path.
func (h *Host) open(path string) (*openLibrary, error) {
	server, release, err := h.Open(path)
	if err != nil {
		return nil, err
	}
	return &openLibrary{path: path, server: server, handler: server.routes(), release: release}, nil
}

// snapshot returns the open library, or nil.
func (h *Host) snapshot() *openLibrary {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.current
}

// openPath returns the folder of the open library, or an empty string.
func (h *Host) openPath() string {
	if current := h.snapshot(); current != nil {
		return current.path
	}
	return ""
}

// forgetProblem drops the problem when it is about the library in path.
func (h *Host) forgetProblem(path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.problem != nil && h.problem.Path == path {
		h.problem = nil
	}
}

// view describes the libraries as the API shows them to someone
// looking at the one in the folder current, or at none when it is empty.
func (h *Host) view(current string) librariesView {
	h.mu.RLock()
	problem := h.problem
	h.mu.RUnlock()
	view := librariesView{Home: h.Home.Dir(), Current: current, Problem: problem, Libraries: []libraryView{}}
	for _, path := range h.Home.Libraries() {
		view.Libraries = append(view.Libraries, libraryView{
			Path: path, Name: h.nameOf(path), State: stateOf(path, view.Current),
		})
	}
	return view
}

// nameOf returns what the library in path is called.
func (h *Host) nameOf(path string) string {
	if path == h.Home.Dir() {
		return defaultName
	}
	return filepath.Base(path)
}

// stateOf says whether the library in path is open, closed or missing.
func stateOf(path, current string) string {
	if path == current {
		return stateOpen
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return stateMissing
	}
	return stateClosed
}

// writeCoded writes a JSON error response that carries a code the
// interface can act on.
func writeCoded(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": message, "code": code})
}
