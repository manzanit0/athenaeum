# Athenaeum

A self-hosted ebook library for one person: one Go binary serving a JSON
API and an embedded React interface.

![The library as a shelf of covers, with categories, languages and formats to narrow it by](docs/screenshots/library.png)

```sh
curl -fsSL https://raw.githubusercontent.com/manzanit0/athenaeum/master/install.sh | sh
athenaeum   # http://localhost:8080, first library in ./data
```

Also available as a Docker image (`ghcr.io/manzanit0/athenaeum`, with
calibre included) and as a macOS app on each
[release](https://github.com/manzanit0/athenaeum/releases).

## Features

- **Import** EPUB, MOBI, AZW3, PDF, DOCX, Pages and more; title, authors,
  series, cover and other details are read from the file.
- **Browse** as a cover grid or sortable list, search, and narrow by
  nested categories (`History / Military`), language and format.
- **Edit** any field and the cover, or find a cover online; files on
  disk are renamed to match.
- **Convert** EPUB ⇄ AZW3 and PDF/DOCX → EPUB/AZW3 with no dependencies;
  many more formats when calibre is installed.
- **Restore** scanned PDFs into a clean EPUB with a language model, with
  the cost estimated and capped up front.
- **Read** EPUB, PDF, TXT and Kindle formats in the browser.
- **Manage a Kindle** over USB: list, remove, import and send books,
  converting on the way and setting home-screen covers.
- **Sync with MEGA** both ways or one way, always previewed book by book
  before anything changes; losing versions go to a trash, not away.
- **Multiple libraries**, each a plain folder, switchable without a
  restart.

## Tech decisions

- **One static binary.** The React build is embedded with `go:embed`
  and SQLite is the pure-Go `modernc.org/sqlite`, so there is no C
  toolchain or runtime dependency.
- **The filesystem is the source of truth.** Books live as
  `Author/Title - Author.ext` with a JSON sidecar per book; the SQLite
  database is an index that a rescan can rebuild from the folder alone.
- **Native converters first.** EPUB, KF8/AZW3, PDF reflow and DOCX are
  implemented in Go and checked against calibre's output; calibre is an
  optional fallback, not a requirement.
- **The model only reads and judges.** Restoring a PDF uses Claude
  through narrow tools (`read_pages`, `save_page`, `set_headings`, …)
  on top of [docker-agent](https://github.com/docker/docker-agent); it
  never touches files, and deterministic code assembles the EPUB.
- **Three-way sync.** MEGA sync keeps the last agreed state per file, so
  it can tell which side changed and propagate edits and deletions
  instead of resurrecting them. It runs on the Go packages of
  [mega-cli](https://github.com/manzanit0/mega-cli), compiled in.
- **Secrets sealed at rest.** The MEGA session and API key are stored
  with AES-256-GCM, keyed by a passphrase (`ATHENAEUM_SECRET`) or a
  per-library key file. The password itself is never stored.
- **No auth by design.** It is meant for one person on a trusted network;
  put it behind HTTPS if it leaves your machine.
- **Tested against real stand-ins.** Go and Playwright tests run the
  real server with a fake `ebook-convert` and a MEGA backed by a local
  folder.

## Development

```sh
task        # list tasks
task test   # Go tests
task e2e    # Playwright journeys
task dev    # Vite dev server proxying /api to :8080
```

`web/dist` is committed because `go:embed` needs it at compile time; run
`task web` after changing `web/src`.
