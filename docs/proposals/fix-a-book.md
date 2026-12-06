# Fixing a book: user journeys

Proposal, not built.

## Summary

Athenaeum gains one place where a book that is not right is put right: a Fix page per book, which says what is wrong with the cover, the details and the files, and repairs each on its own or all at once.

- **Three repairs.** A cover that is missing or no good is replaced from the internet. Missing details are suggested by Claude, which reads the opening pages and looks the book up. A book with no EPUB or AZW3 is converted, by the built-in converter when it can and by Claude when it cannot.
- **Athenaeum notices, the person decides.** Books that need fixing are a shelf of their own, and their page says so. Nothing is checked by a model until someone asks.
- **One rule about what changes.** What is empty is filled in. Whatever would replace something a book already has is shown first and waits for a yes.
- **Everything can be put back.** A fix keeps what it replaced for 30 days.
- **Restore is folded in.** Today's "Restore…" becomes the Files step of the Fix page, and learns to make an AZW3 as well.
- **Six journeys are new**: noticing, fixing a cover, filling in details, converting, fixing everything at once, and fixing several books.

The pictures are mock-ups made by editing the running pages with a sample library, so type, spacing and colour are the application's own. Names, numbers and costs in them are made up.

## What is there today

The three repairs exist in part, in three places, and nothing says a book needs them.

| Need | Today | What is missing |
| --- | --- | --- |
| A cover | "Find cover online" and "Upload cover" in the edit view. A book without one shows its title on cloth. | Nothing lists the books without a cover. A cover that is tiny or cannot be opened is not noticed at all. |
| Details | The form in the edit view, filled from the file at import. | A PDF named `lead_line_carrow_1974.pdf` arrives with that as its title, no author and nothing else, and stays that way until someone types. |
| EPUB or AZW3 | "Convert to" in the edit view; "Restore…" for PDFs, which makes an EPUB with Claude. | A conversion that fails on scans says so; one that comes out badly does not. Restore makes no AZW3. |

## What comparable apps do

Twelve library and media managers were read for how a person notices an item that is wrong, where the fix lives, and what changes without asking. Findings are from each project's own documentation or source, read on 6 December 2026.

| App | Noticing | Where the fix lives | Applied or reviewed | Empty only, or overwrite | Undo |
| --- | --- | --- | --- | --- | --- |
| [calibre](https://manual.calibre-ebook.com/metadata.html) | Search `cover:false`; the [Quality Check plugin](https://github.com/kiwidude68/calibre_plugins/wiki/Quality-Check) lists missing details and small covers | Edit metadata menu, on the selected books | Asks before applying; [review per book and per field](https://raw.githubusercontent.com/kovidgoyal/calibre/master/src/calibre/gui2/metadata/diff.py) | A blank download keeps the original; tags merge | The original file is kept when [polishing](https://raw.githubusercontent.com/kovidgoyal/calibre/master/src/calibre/gui2/actions/polish.py) |
| [Calibre-Web](https://raw.githubusercontent.com/janeczku/calibre-web/master/cps/static/js/get_meta.js) | Nothing | Fetch dialog on the edit page | Picking a result fills the form; Save applies | Overwrites title, authors, description; merges tags | None |
| [Calibre-Web-Automated](https://github.com/crocodilestick/Calibre-Web-Automated) | Nothing | The ingest pipeline | Automatic | A setting: overwrite, or fill what is missing | Originals kept in a folder |
| [Kavita](https://wiki.kavitareader.com/guides/admin-settings/mediaissues/) | A Media Issues tab that clears itself | Outside the app | Not applicable | An [uploaded cover is locked](https://wiki.kavitareader.com/guides/scanner/) | Not applicable |
| [Komga](https://komga.org/docs/guides/edit-metadata) | [Media Analysis](https://komga.org/docs/guides/scan-analysis-refresh/) lists files in error | Edit screen | Not applicable | A field edited by hand is locked | None |
| [Audiobookshelf](https://www.audiobookshelf.org/docs/documentation/libraries/book-library/book-metadata) | An Issues filter on the library | Match tab on the item; Quick Match on a selection | Match: a tick box per field. Quick Match: automatic | Quick Match fills what is missing; overwriting cover and details are two separate opt-ins | None |
| [Grimmory](https://grimmory.org/docs/metadata/metadata-center/) | A completeness score on the book | Metadata Center on the book | Current beside fetched, copied per field; an optional [review queue](https://grimmory.org/docs/metadata/metadata-fetch-configuration/) | "Replace Missing Only" by default; locks per field | Per field before saving |
| [Jellyfin](https://raw.githubusercontent.com/jellyfin/jellyfin-web/master/src/strings/en-us.json) | Not found | Identify and Refresh on the item | Mode chosen per refresh | "Search for missing metadata" or "Replace all"; images separately | Not found |
| [beets](https://beets.readthedocs.io/en/stable/guides/tagger.html) | A log of what was skipped | The import | Automatic above a similarity threshold, asks below it | Not applicable | Import "as is" |
| [Zotero](https://www.zotero.org/support/retrieve_pdf_metadata) | A PDF without a parent item | Automatic when a PDF is added | Automatic | Makes a new record | "Undo Retrieve Metadata" |
| [Paperless-ngx](https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/dev/docs/usage.md) | An inbox tag | Document page; a workflow action | Page: accept or reject. Workflow: automatic | Only empty fields; tags added, never replaced; only existing tags | Not found |
| [paperless-gpt](https://github.com/icereed/paperless-gpt) | A tag | A companion page | One tag for review, another for automatic | Per field | History with undo |

### Patterns that hold up

- **Fill what is empty; overwriting is a separate yes.** Audiobookshelf's Quick Match, Grimmory's default, Paperless's workflow action and calibre all leave a filled field alone unless told otherwise. Calibre-Web is the counter-example: one click overwrites the title, authors and description in the form.
- **Now beside suggested, accepted per field.** calibre's review, Audiobookshelf's Match tab and Grimmory's Metadata Center all show both values and take the answer field by field. Zotero and Calibre-Web apply a whole record.
- **The cover is decided apart from the text.** calibre offers "only metadata, only covers, both"; Audiobookshelf has "Update Cover" and "Update Details"; Jellyfin has "Replace existing images". None of the twelve bundles them.
- **What a person typed is protected.** Komga locks a field when it is edited, Kavita an uploaded cover, Grimmory and Jellyfin offer a lock per field.
- **The automatic path skips rather than guesses.** beets applies a match only above a threshold, and its quiet mode skips what needs an opinion and logs it. Audiobookshelf's own documentation warns that Quick Match can pick the wrong book.
- **Several at once means: run in the background, then a queue of what needs a look.** calibre's bulk download ends in a review and marks the books that failed; Grimmory has a manual review queue; Komga an inbox of new duplicates.
- **A repair that rewrites a file keeps the original.** calibre saves it as `ORIGINAL_EPUB`, its editor makes a checkpoint before an automatic fix, and Calibre-Web-Automated keeps every processed file.
- **Trouble is a filter that clears itself.** Audiobookshelf's Issues, Kavita's Media Issues, Komga's Media Analysis. Calibre-Web has nothing, and a library there fills with books nobody knows are broken.
- **Say where a suggestion came from.** beets shows a similarity figure, Grimmory a match score and the provider of each value.
- **Keep the model to what already exists.** Paperless-ngx assigns only existing tags, correspondents and types unless told otherwise. No ebook app read does this yet.

### Guidance outside the apps

- **Recovering from a wrong answer must be easy.** Microsoft's [Guidelines for Human-AI Interaction](https://www.microsoft.com/en-us/haxtoolkit/library/), guideline 9: "Make it easy to edit, refine, or recover when the AI system is wrong."
- **Sources belong in the explanation.** Google's [People + AI Guidebook](https://pair.withgoogle.com/chapter/explainability-trust/) asks for where the data came from to be part of the explanation, and for confidence to be shown so that people know how far to trust a result.
- **A short list of tasks, with few states.** GOV.UK's [task list](https://design-system.service.gov.uk/components/task-list/) lets people do tasks in any order, uses as few statuses as possible and keeps "Completed" plain so the rest stands out. It also says to use the pattern only where it is needed, which argues for three sections and not ten.

## Design decisions

Each decision follows a pattern above or a habit Athenaeum already has.

| Decision | What it means here | Precedent |
| --- | --- | --- |
| One Fix page per book | `/books/12/fix` has three sections: Cover, Details, Files. Each says what is wrong, what would fix it and what that costs. | GOV.UK task list; Grimmory's Metadata Center |
| A shelf, not a badge | "Needs fixing" is a row in the shelves panel with a count. It is absent when the count is zero. Covers on other shelves carry no mark. | Audiobookshelf's Issues filter; Kavita |
| Checks are free and local | What counts as wrong is decided by plain code when a book is added, edited or rescanned. No model is involved in noticing. | calibre's Quality Check |
| Empty is filled, the rest asks | A fix writes into empty details without asking. A suggestion that replaces a value is shown beside it and waits. | Audiobookshelf, Grimmory, Paperless-ngx, calibre |
| What you typed is yours | A detail saved from the edit form, and a cover uploaded or chosen by hand, is never offered for replacement by a fix of several books. | Komga, Kavita |
| The cover is its own step | It is found without a model, and has its own button. | calibre, Audiobookshelf, Jellyfin |
| A cover is used unasked only for the same ISBN | Fixing everything, or several books, uses a found cover only when the catalogue holds it for the book's ISBN. Found by title and author, it waits to be chosen. | beets' threshold; `covers` already ranks ISBN matches first |
| Every suggestion names its source | "Title page, page 3", "Open Library, matched by ISBN". A guess is called a guess and left unticked. | Google PAIR; Grimmory, beets |
| The model reads and judges, code writes | Claude gets narrow tools: read pages, search the catalogues, suggest a detail. It never writes to the library. ISBNs are checked, dates parsed and languages matched by code before anything is shown. | Restore's existing design |
| No invented text | A description comes from the book's own blurb or a catalogue record. Claude does not write one. | "The words stay as written" in Restore |
| Categories only from the library's own | A suggested category is one the library already has. | Paperless-ngx |
| Cost first, with a ceiling | Every step with Claude shows pages to send, an estimate and the amount at which it stops, before it starts. | Restore |
| Put back for 30 days | A fix keeps the cover, details or EPUB it replaced. Activity offers "Put back". | Zotero; calibre's `ORIGINAL_EPUB` |
| "Fine as it is" | A book can be taken off the shelf without being changed, check by check or whole. | Komga's Ignore on duplicates |
| Admins only | Readers see no shelf, no notice and no Fix page; the routes answer `403`. | The multi-user proposal |

## What counts as needing fixing

A book is on the shelf when at least one of these holds. They are few on purpose: a shelf that lists half the library is ignored.

| About | Check | In the book's words | Repair | Uses Claude |
| --- | --- | --- | --- | --- |
| Cover | There is none | No cover | Find one online, upload one | No |
| Cover | The file is missing or is not an image | Cover cannot be opened | The same | No |
| Cover | The shorter side is under 300 pixels | Cover too small | The same, or make one from the title | No |
| Cover | It is wider than it is tall | Cover is not the shape of a book | The same | No |
| Details | No author | No author | Suggest details | Yes |
| Details | The title looks like a file name: underscores, an extension, no spaces | Title looks like a file name | Suggest details | Yes |
| Details | Nothing is written down: no description, publisher, date, language or ISBN | Details missing | Suggest details | Yes |
| Files | No EPUB and no AZW3 | No EPUB | Convert | Only when the built-in converter cannot |
| Files | A file that cannot be opened | Damaged file | Convert from another file, or add a good one | No |
| Files | The last conversion came out badly: no chapters, or many lines ending mid-sentence | Poor conversion | Convert with Claude | Yes |

Three notes:

- **A missing ISBN, series or category alone does not put a book on the shelf.** Many good books have none. They are suggested when details are being suggested anyway.
- **"Details missing" reuses a state the book page already has**, the one that reads "Nothing has been written down about this book yet."
- **A check that was waved away stays away** until the thing it looked at changes.

## Journey 1: noticing

Athenaeum says which books need fixing, in the shelves panel and on the book itself.

![The shelf called Needs fixing, with five books and what is wrong with each](fix-a-book/shelf.png)

*Step 2: the shelf, with what is wrong under each book.*

1. The shelves panel has a row "Needs fixing" under "All books", with a count. It is not there when nothing needs fixing.
2. The shelf lists those books. Where the format normally stands, each says what is wrong.
3. A book that needs fixing says so on its own page, above its description, with a link to the Fix page. A book that needs nothing shows nothing.
4. In the edit view, "Fix this book…" takes the place of "Restore…" at the end of the Files actions, for every book.
5. After books are added, the notice says how many of them need fixing and leads to the shelf.

![The page of a book with a note that it has no cover, is missing details and has no EPUB](fix-a-book/book-notice.png)

*Step 3: the note on the book page.*

The need also shows up where things go wrong. A conversion that comes out badly says what is wrong with it and leads to the Fix page, as a failed conversion of a scanned PDF leads to Restore today.

![The Files part of the edit view, where a poor conversion offers to fix the book](fix-a-book/poor-conversion.png)

*A conversion that came out badly.*

What can go wrong:

- **The shelf is long after the first rescan**: it sorts and searches like any shelf, and "Fix all…" handles it in one go (journey 6).
- **A book is listed that is fine**: "This book is fine as it is" on its Fix page removes it.

## Journey 2: the Fix page

The page lists what is wrong in three sections, and each section holds its own repair.

![The Fix page of a book with no cover, missing details and only a scanned PDF](fix-a-book/fix-page.png)

*The Fix page of a book with all three things wrong.*

1. The page opens on a sentence saying how many things need fixing, and what fixing all of them would cost.
2. Each section has a mark and a few words at its right: red for something to fix, green for "Nothing to fix". A section with nothing to fix is one line.
3. Cover, Details and Files can be fixed in any order. "Fix all three" does them in the order that helps: details first, because an ISBN finds the right cover.
4. At the bottom, "This book is fine as it is" takes the book off the shelf.

## Journey 3: fixing a cover

The section shows the cover the book has beside the ones found online, and one press uses the closest.

![The Cover section for a book whose cover is 60 by 90 pixels](fix-a-book/cover-too-small.png)

*A cover that is there but too small.*

1. Opening the page searches Open Library and Google Books for the book as it is filed, as "Find cover online" does today.
2. The section shows the cover now, and up to three found covers with their source and size. The closest is outlined.
3. "Use this cover" saves the outlined one. Pressing another cover outlines that one.
4. "Search again…" opens today's cover finder, where the title, author and ISBN can be changed.
5. "Upload one" takes an image file. For a cover that is there but poor, "Make one from the title" uses the title cover the Kindle already gets, and "Keep this cover" stops the check.

What can go wrong:

- **Nothing is found**: the section says so and offers "Search again…", "Upload one" and, with Claude set up, a pointer to Details: a book with an ISBN is far easier to find a cover for.
- **The websites cannot be reached**: the section names which, as the cover finder does.
- **The cover on file cannot be opened**: the shelf shows the title on cloth in its place, and the section says the file is damaged.

## Journey 4: filling in details

Claude reads the pages that say what a book is, looks it up, and suggests what is missing; the person ticks what to keep.

![The Details section with eight suggestions, each with what the book says now and where the suggestion is from](fix-a-book/details-review.png)

*Step 4: the suggestions, with where each is from.*

1. The section lists what is filled in and what is missing, with the pages it would send and what that costs.
2. "Suggest details" starts it. It takes under a minute and shows in Activity.
3. Claude reads the first 8 pages and the last 4, where the title page, the copyright page and the blurb are. It searches Open Library and Google Books by the ISBN it found, or by title and author.
4. The section then lists a row per detail: what the book says now, what is suggested, and where that came from.
5. Suggestions for empty details are ticked. A suggestion that replaces a value is ticked only when the value is one a check faulted, such as a title that looks like a file name; it is marked either way. Guesses are never ticked.
6. "Save 7 details" saves the ticked rows. "Change them before saving" opens the edit form with them filled in.

What can go wrong:

- **The book and the catalogue disagree**, on the year for instance: the book's own pages win, and the row says what the catalogue has.
- **Nothing is found for a detail**: the row says "Nothing found" and where it looked.
- **The catalogue record is another edition**: publisher, date and ISBN are taken only from a record matched by ISBN. A match by title and author gives the description alone.
- **The file has no pages that can be read**: the section says so, and the search runs on the title and author alone.
- **No API key**: the section asks for it once, as Restore does.

## Journey 5: making an EPUB and an AZW3

The Files section converts with the built-in converter when it can, and offers Claude when it cannot or when the result is poor.

1. For a file the built-in converter reads, the section offers "Make an EPUB and an AZW3", which is free and takes seconds.
2. For a scanned PDF, or after a poor conversion, it explains why the built-in converter is not enough and offers "Convert with Claude", with the pages to send, the estimate and the ceiling.
3. "Make" chooses "EPUB and AZW3" or "EPUB only". Claude makes the EPUB; the AZW3 is made from it by the built-in converter.
4. It runs as Restore does: a sample of 10 pages first, ending there if the book would not come out well, otherwise to the end.
5. The outcome lists the passages that could not be read with certainty, as today.

This is today's Restore, moved. `/books/12/restore` leads to the Fix page, and the page keeps its stages, its report and its limits.

What can go wrong:

- **The book already has an EPUB**: the new one takes its place, and the old one can be put back for 30 days. Today it is gone.
- **Claude ends after the sample**: only those pages are paid for, and nothing is added.
- **A format nothing here reads**, such as MOBI without calibre: the section says so, and says what would: calibre, or the Docker image.

## Journey 6: fixing everything, and several books

One press does all a book needs, without anyone watching; what needs an answer waits.

![The Fix page while everything is being fixed, step by step](fix-a-book/running.png)

*Fixing everything in one book.*

1. "Fix all three" on a book, or "Fix all 5…" on the shelf, or "Fix…" in the bar of selected books, starts it.
2. For several books a dialog says what would be done, to how many books, and what each part costs. Each part can be unticked.
3. It runs in the background. The page and Activity show how far it has come and what it has cost so far.
4. Empty details are filled in. A cover is used when it is the cover of the book's ISBN. An EPUB and an AZW3 are added.
5. Whatever would replace something, and a cover found only by title, is not applied. The book stays on the shelf, which now says what is waiting: "2 suggestions to look at", "3 covers to choose from".
6. The outcome lists what was done with "Put back" beside each, how long it took and what it cost.

![A dialog listing what fixing five books would do and cost](fix-a-book/fix-several.png)

*Step 2: what fixing five books would do.*

![The outcome of a fix: a cover, five details and two files added, each of which can be put back](fix-a-book/outcome.png)

*Step 6: what was done to one book.*

![The shelf after fixing five books: two are gone, three wait for a decision](fix-a-book/waiting.png)

*Step 5: the shelf afterwards. It is also the list of what is waiting.*

What can go wrong:

- **The ceiling is reached**: it stops, keeps what is done, and says which books are left.
- **It is stopped**: the same. Pages already read are paid for.
- **One book fails**: the others carry on, and the failed one stays on the shelf with the reason.
- **A fix was wrong**: "Put back" on the outcome or in Activity returns the cover or the details to what they were, and removes the files it added.

## How it would be built

- **Checks** live in a new `internal/fix` package: one function from a book and its files to a list of findings. The library runs it on import, edit and rescan and stores the result in the index, so that the shelf is a query. Waved-away checks go in the book's sidecar, so they survive a rescan and a sync.
- **Details** follow `internal/restore`: a session on docker-agent with three tools, `read_pages`, `search_catalogues` and `suggest_detail`. The last takes a field, a value, a source and whether it is a guess; code validates it and holds it. Catalogue search reuses the sources in `internal/covers`.
- **Suggestions** are held with the job until saved or discarded; nothing is written to the book before that.
- **Put back** keeps the replaced cover, details and file under the library's details folder for 30 days, keyed by job.
- **Routes**, all for admins: `GET /api/books/{id}/fix` for the findings and what each repair would involve, `POST /api/books/{id}/fix` to start one or all, `POST /api/books/{id}/fix/details` to save chosen suggestions, `POST /api/fixes` for several books, `POST /api/jobs/{id}/undo`. `GET /api/books` and the facets learn the shelf.
- **Order of work**: the checks, the shelf and the Fix page with the cover step first, since they need no model; then details; then Restore moved into Files with the AZW3; then several books at once.

## Decisions to take

The journeys assume the first answer to each.

| Question | Assumed | The alternative |
| --- | --- | --- |
| Does a book with only "details missing" go on the shelf? | Yes, when nothing at all is written down | Only no author and file-name titles count; thin details show on the Fix page alone |
| How small is too small for a cover? | Under 300 pixels on the shorter side | Under 500, which is where a Kindle screen starts to show it |
| Does Claude ever write a description? | No. Blurb or catalogue only | Offer one, marked as written by Claude and never ticked |
| Can Claude suggest a new category? | No. Only ones the library has | Yes, unticked |
| Is a cover found by title ever used unasked? | No | Yes, when title and author match exactly and it is the only one found |
| Should books be checked with Claude as they are added? | No. Noticing is free; Claude runs when asked | A setting that fixes each new book up to a monthly ceiling |
| Does "Convert with Claude" take sources other than PDF? | No, PDF only at first, as Restore | Word documents next; MOBI needs a reader first |
| How long is what a fix replaced kept? | 30 days | Until the next sync, or for ever |

Left out on purpose: repairing the inside of an EPUB that opens (broken links, missing contents), finding duplicates, merging editions, and fixing books on the Kindle.
