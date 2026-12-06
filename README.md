# Athenaeum

A self-hosted ebook library for one person, or for a few with accounts
turned on: one Go binary serving a JSON API and an embedded React
interface.

![The library as a shelf of covers, with categories, languages and formats to narrow it by](docs/screenshots/library.png)

## Features

- 📚 **Library**: covers or list, search, nested categories
- 📥 **Import**: EPUB, MOBI, AZW3, PDF, DOCX, Pages; details read from the file
- ✏️ **Edit**: details and covers, with cover search online
- 🔄 **Convert**: EPUB ⇄ AZW3, PDF/DOCX → EPUB, no calibre needed
- 🪄 **Restore**: scanned PDFs → clean EPUB with Claude
- 📖 **Read**: in the browser
- 📱 **Kindle**: send, remove and import over USB
- ☁️ **MEGA sync**: two-way, previewed before it runs
- 🗂️ **Libraries**: several, each a plain folder
- 👥 **Accounts**: optional; admins manage, readers browse and download

## Installation

Athenaeum runs either as a **web server** you open in a browser, or as
a **macOS app** with its own window. Out of the box there is no sign-in,
so keep it on a trusted network or turn on [accounts](#accounts).

### Web server (Linux, macOS)

```sh
curl -fsSL https://raw.githubusercontent.com/manzanit0/athenaeum/master/install.sh | sh
athenaeum   # http://localhost:8080, library in ./data
```

Or with Docker, which bundles calibre for extra formats:

```sh
docker run -p 8080:8080 -v athenaeum-data:/data ghcr.io/manzanit0/athenaeum
```

### macOS app

Download `Athenaeum-<version>-macos-universal.zip` from the latest
[release](https://github.com/manzanit0/athenaeum/releases), unzip it and
move `Athenaeum.app` to Applications. It is not notarized, so allow it
under **System Settings → Privacy & Security** the first time.

## Accounts

Set `ATHENAEUM_USERS=1` on the web server to require a sign-in. The macOS
app never does.

```sh
docker run -p 8080:8080 -e ATHENAEUM_USERS=1 -v athenaeum-data:/data ghcr.io/manzanit0/athenaeum
```

- **The first person to open the server becomes its admin**, so set it
  up before exposing it.
- **Admins** do everything, and add people from the Users page. Each new
  person gets a temporary password to be passed on by hand, and chooses
  their own at first sign-in. No email is involved.
- **Readers** browse, read in the browser and download, in every
  library. They cannot add or edit books, use the Kindle, sync or
  restore.
- **Locked out?** Another admin can reset the password, or run
  `athenaeum -reset-password <username>` on the server for a temporary
  one.

Serve it over HTTPS when it leaves your network. The design is in
[docs/proposals/multi-user.md](docs/proposals/multi-user.md).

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
- **Accounts are opt-in, and one table decides access.** Without
  `ATHENAEUM_USERS` nothing asks who you are. With it, every route
  declares whether it is for admins, readers or anyone, so no handler
  checks roles itself. Accounts live in the home folder, outside any
  library; passwords are kept as PBKDF2 hashes and sessions as hashes
  of their tokens.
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
