# Fixing a book: user journeys

Built, except for the two parts listed under [What is not built yet](#what-is-not-built-yet).

## Summary

A book that is missing its cover, its details or an EPUB says so on its own page, in the place where the missing thing would be, with one quiet link that fills it.

- **The gap is the prompt.** Under a title-on-cloth cover: "Find a cover". Beside "Nothing has been written down about this book yet": "Suggest details with Claude". As the last row of Files: "EPUB: none yet. Make one".
- **Nothing anywhere else.** No list of books to fix, no mark on the shelves, no new section, no new page, no button on books that are complete. A book with nothing missing looks as it does today.
- **One action per gap.** Each link opens one small step with one main button. Everything rarer is one level down, or in "Edit book" where it already is.
- **Empty is filled, replacements are shown.** Suggested details fill what is empty; the one case that replaces something, a title that is a file name, shows what it replaces.
- **Book first, then catalogues, then the web.** Claude reads the book's own pages, looks it up in Open Library and Google Books, and only when details are still missing searches the web. The page says what it is doing as it goes, and keeps the steps behind "What Claude did".
- **Checking is asked for, not offered.** A book whose details are filled in but may be wrong is checked from "Edit book": "Check details with Claude" compares them with what the book prints. It is the one link that is always there, and it is where details are changed anyway.
- **Easy to ignore, easy to take back.** A link costs nothing to leave alone. Every change says "Undo".
- **Four journeys**: the book page, the cover, the details, the EPUB. Fixing several books, and a list of them, are left for later.

The pictures are mock-ups made by editing the running pages with a sample library, so type, spacing and colour are the application's own. Names, numbers and costs in them are made up.

## What is there today

The three repairs exist in part, in three places, and nothing says a book needs them.

| Need | Today | What is missing |
| --- | --- | --- |
| A cover | "Find cover online" and "Upload cover" in the edit view. A book without one shows its title on cloth. | Nothing lists the books without a cover. A cover that is tiny or cannot be opened is not noticed at all. |
| Details | The form in the edit view, filled from the file at import. | A PDF named `lead_line_carrow_1974.pdf` arrives with that as its title, no author and nothing else, and stays that way until someone types. |
| EPUB or AZW3 | "Convert to" in the edit view; "Restore…" for PDFs, which makes an EPUB with Claude. | A conversion that fails on scans says so; one that comes out badly does not. Restore makes no AZW3. |

## What comparable apps do

Twelve library and media managers were read for how a person notices an item that is wrong, where the fix lives, and what changes without asking. This was the first round of reading; the design keeps what it found about changing things, and no longer follows it on lists and fixing several at once. Findings are from each project's own documentation or source, read on 6 December 2026.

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

### What minimal products do with a suggestion on one item

A second round of reading asked a narrower question: how do products known for staying out of the way offer an optional repair on a single item's page? Read on 6 December 2026. Plex's support site refused automated reads, Material 3's site and Google's People + AI Guidebook could not be read without a browser, and neither is relied on.

| Source | What it says or does |
| --- | --- |
| [NN/g, progressive disclosure](https://www.nngroup.com/articles/progressive-disclosure/) | Show the few options most people need; put the rare ones behind one clearly labelled control. Two levels work; three confuse. |
| [NN/g, empty states](https://www.nngroup.com/articles/empty-state-interface-design/) | An empty area should say what is missing and give a direct way to fill it: an action, not an instruction. |
| [Apple HIG, buttons](https://developer.apple.com/design/human-interface-guidelines/buttons) | The prominent style is for the most likely action; one or two prominent buttons in a view at most. |
| [Apple HIG, pull-down buttons](https://developer.apple.com/design/human-interface-guidelines/pull-down-buttons) | Do not hide the main action in a menu; a "more" menu saves room and costs discoverability. |
| [Apple HIG, machine learning](https://developer.apple.com/design/human-interface-guidelines/machine-learning) | Offer few options, fitting without scrolling, the likeliest first and preselected. Below a confidence threshold, do not suggest. Say what a suggestion is based on. Make corrections immediate. |
| [GOV.UK, button](https://design-system.service.gov.uk/components/button/) | Avoid several main buttons on a page; simplify before adding secondary ones; a link can sit beside a button. |
| [Android, buttons](https://developer.android.com/develop/ui/compose/components/button) | A filled button is for the main action, ideally one per page; text buttons are for low-emphasis actions. |
| [Laws of UX, Hick's law](https://lawsofux.com/hicks-law/) | Deciding takes longer the more choices there are: reduce them, mark a recommended one, split into steps. |
| [Microsoft HAX guidelines](https://www.microsoft.com/en-us/haxtoolkit/library/) | G3 time services to context; G4 show what is relevant; G7 easy to invoke; G8 easy to dismiss or ignore; G9 easy to correct; G10 narrow the service when in doubt; G11 say why. |
| [Notion, covers](https://www.notion.com/help/customize-and-style-your-content) | A page without a cover shows nothing at rest; "Add cover" appears at the top of the page, and "Change cover" on a cover that is there. |
| [Linear, Triage Intelligence](https://linear.app/docs/triage-intelligence) | Suggestions for one issue sit in one place under its title, each accepted or declined, with the reasoning a hover away. |
| [GitHub, suggested topics](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/classifying-your-repository-with-topics) | Suggestions sit under the field they would fill, each with an accept and a decline. |
| [GitHub, suggested changes](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/reviewing-changes-in-pull-requests/incorporating-feedback-in-your-pull-request) | A suggestion has an accept and no decline: leaving it alone is the dismissal. |
| [Google Docs, Gemini](https://support.google.com/docs/answer/13447609) | One entry point; results appear in place, accepted one by one or all at once. |
| [Apple Music, artwork](https://support.apple.com/guide/music/add-artwork-mus1c6803257/mac) | Artwork is added on the item itself, by dropping an image where the artwork goes. |
| [Raindrop.io](https://help.raindrop.io/bookmarks) | No prompt at all; a single "Refresh preview" re-fetches title and thumbnail. |

### What follows from it

- **The gap is the place.** A prompt belongs where the missing thing would be, and exists only while it is missing (NN/g empty states; HAX G3, G4; Notion).
- **Repairs are links, not buttons.** The page already has its main button, "Send to Kindle". A repair is text-weight (GOV.UK; Apple; Android).
- **One action per gap, the rest one level down.** Uploading a cover or searching differently live inside the step the first action opens (NN/g progressive disclosure; Hick's law).
- **Candidates after a click, few, the best preselected.** Nothing is searched or shown until asked for (Apple machine learning; HAX G7).
- **Suggestions sit in the fields they fill, accepted together.** With the source beside each (Linear; GitHub topics; Google Docs; HAX G11).
- **A weak suggestion is not shown.** No guesses, no confidence figures (Apple machine learning; HAX G10).
- **Dismissal is doing nothing.** A quiet link needs no close button (HAX G8; GitHub suggested changes).
- **Corrections are immediate.** Every change offers "Undo" (Apple machine learning; HAX G9).

## Design decisions

| Decision | What it means here | Follows |
| --- | --- | --- |
| Prompts live on the book page, in the gap | Three possible links, each where the missing thing would be. None when nothing is missing. | NN/g empty states; Notion |
| Nothing outside the book page | No list, shelf, section, badge or notice. Shelves and other pages are unchanged. | HAX G3; the first two rounds of feedback on this proposal |
| A repair is a link | Same weight as "Download" in the Files list. No new buttons on the page. | GOV.UK; Apple; Android |
| One action per gap | "Find a cover", "Suggest details with Claude", "Make one". Alternatives are inside the step, or in "Edit book" as today. | NN/g progressive disclosure |
| Nothing is looked up until asked | The page does not search for covers or call Claude when it opens. | HAX G7; cost |
| Covers: four at most, best first and chosen | One press of "Use this cover" takes the closest; pressing another cover chooses that one. | Apple machine learning; Hick's law |
| Empty is filled, a replacement is shown | Suggestions fill empty details. A title that looks like a file name is the one thing replaced, and the row shows what it replaces. | Audiobookshelf, Grimmory, Paperless-ngx, calibre |
| Every suggestion names its source | "Title page, page 3", "Open Library, by ISBN", or the website, linked to the page, in small type at the end of the row. | Apple machine learning; HAX G11 |
| The web is the last resort | Searched only after the book and the catalogues, and only for what is still missing. It fills gaps and never replaces what is written down. | Cost; edition mix-ups |
| The work is visible | While Claude works the line names the step under way and lists the steps done. Afterwards they fold behind "What Claude did". | HAX G2; Apple machine learning |
| No guesses, no invented text | A detail Claude is not sure of is left out. A description comes from the book's blurb, a catalogue record or a page of the web that prints it. |
| The edition when it is known, the work when it is not | Publisher, date and ISBN are always tried for. Best is what the book prints, then a record found by its ISBN, then the record or web page that fits best. A date that is unclear becomes the year the work was first published. | Feedback on the build |
| Categories come from the library first | Claude files the book under one to three categories. It uses one the library has when one fits, and makes a new one only when none does; the row says which are new. | Feedback on the build | Apple machine learning; HAX G10 |
| The model reads and judges, code writes | Claude gets narrow tools: read pages, search the catalogues, search the web, read a web page, suggest a detail. ISBNs are checked, dates parsed and web values matched against the page by code before anything is shown. | Restore's existing design |
| Cost before spending | The details link carries its cost. Converting with Claude opens today's Restore page, which shows pages, estimate and ceiling first. | Restore |
| Undo | The notice after a change says "Undo". Activity keeps "Put back" for 30 days. | Apple machine learning; HAX G9; Zotero |
| No dismissal control | A link that is not wanted is left alone. | HAX G8; GitHub suggested changes |
| Admins only | Readers see none of the links. | The multi-user proposal |

## When a book shows a link

The checks are plain code, run when the book page is asked for. No model is involved in noticing.

| Gap | Shown when | Link | Where | Uses Claude |
| --- | --- | --- | --- | --- |
| Cover | There is none, or the file cannot be opened | Find a cover | Under the cover | No |
| Cover | The shorter side is under 300 pixels, or it is wider than tall | Find a better cover | Under the cover | No |
| Details | Nothing is written down, there is no author, or the title looks like a file name | Suggest details with Claude · about $0.05 | Where the description goes | Yes |
| EPUB | No EPUB, and a file the built-in converter reads | Make one | Last row of Files | No |
| EPUB | No EPUB, and only a scanned PDF; or the EPUB came out with no chapters | Make one with Claude… | Last row of Files | Yes |

A missing ISBN, series or category alone shows nothing: many good books have none. An AZW3 is not prompted for on its own; it is made with the EPUB.

## Journey 1: the book page

A book says what it is missing where it is missing, and nothing else changes.

![The page of a book with no cover, no details and only a scanned PDF: three quiet links](fix-a-book/book.png)

*A book with all three gaps.*

1. Under a cover that is only the title on cloth: "Find a cover".
2. At the end of "Nothing has been written down about this book yet.": "Suggest details with Claude · about $0.05".
3. As the last row of Files, in grey where a file would be: "EPUB. None yet." and "Make one", or "Make one with Claude…" when the pages are scans.
4. A book that has all three shows none of this.

![The page of a complete book, unchanged](fix-a-book/book-complete.png)

*A book with nothing missing: the page as it is today.*

The edit view keeps what it has: "Find cover online", "Upload cover", "Convert to" and "Restore…". The links are shortcuts to the same work, offered when it is needed.

What can go wrong:

- **The link is not wanted**: it is left alone. It takes one line and asks for nothing.
- **Claude is not set up**: the details link reads "Suggest details with Claude" without a cost, and the first press asks for the API key once, as Restore does.

## Journey 2: a cover

One press shows a few covers with the closest chosen; a second uses it.

![A dialog with four covers found online, the first chosen](fix-a-book/cover.png)

*Step 2: the covers found.*

1. "Find a cover" searches Open Library and Google Books for the book's ISBN, or its title and author.
2. A dialog shows up to four covers, the closest first and already chosen, each with its source and size.
3. "Use this cover" saves it. Pressing another cover chooses that one instead.
4. The notice says "Cover changed." with "Undo".
5. "None of these?" unfolds what the cover finder has today: the title, author and ISBN to search with, and an upload.

![The book with its new cover and a notice that offers Undo](fix-a-book/cover-chosen.png)

*Step 4: the cover in place.*

The dialog is today's cover finder with the search fields folded away and the first result chosen. It has two buttons and one link, where the previous draft of this proposal had five actions.

What can go wrong:

- **Nothing is found**: the dialog says so and opens with "None of these?" unfolded.
- **The websites cannot be reached**: the dialog names which, as the cover finder does.
- **The cover is small, not missing**: the link reads "Find a better cover", and the dialog shows the cover the book has first, marked "Now".

## Journey 3: the details

Claude reads the pages that say what a book is, looks it up, and the suggestions appear where the details go.

![Suggested details listed where the description goes, each ticked, with its source](fix-a-book/details.png)

*Step 3: the suggestions, in place.*

1. "Suggest details with Claude · about $0.05" starts it. The line says what Claude is doing, for under a minute; the page can be left, and Activity shows it.
2. Claude reads the first 8 pages and the last 4, where the title page, the copyright page and the blurb are. It searches Open Library and Google Books by the ISBN it found, or by title and author.
3. If details are still missing, Claude searches the web and reads the pages that describe the book. See [When the catalogues hold nothing](#when-the-catalogues-hold-nothing).
4. The suggestions take the place of the line: a row per detail with its value and, in small type, where it is from. All are ticked.
5. A row that replaces something says "Instead of" and what.
6. "Save 7 details" saves the ticked rows; the notice offers "Undo". "Discard" puts the line back.

Details Claude is not sure of, and details nothing was found for, have no row. The last row is "Categories": Claude's own choice, with no page or record behind it.

What can go wrong:

- **The book and the catalogue disagree**, on the year for instance: the book's own pages win.
- **The catalogue record may be another edition**: publisher, date and ISBN come from the book or a record matched by ISBN when there is one. Without one they come from the best match by title and author, the row says "by title and author", and the date is the year the work was first published.
- **No category fits**: Claude makes a new one, written like the library's own ("Fiction / Sea Stories"), and the row says "new". A book that has categories keeps them, on the book page and in the check alike.
- **Nothing is found**: the line says "Nothing was found in the book, the catalogues or on the web.", with the steps taken folded under it, and keeps the link to "Edit book".
- **The file has no pages that can be read**: the search runs on the title and author alone.

### When the catalogues hold nothing

Open Library and Google Books miss many books: small presses, older printings, books in other languages. For those, Claude searches the web on its own.

![The line says Claude is reading a website, with the steps done so far under it](fix-a-book/details-web-working.png)

*While it works: what Claude is doing now, and under it what it has done.*

![Two details from a publisher's page, each linked to it, with the steps Claude took unfolded](fix-a-book/details-web.png)

*What the web gave: each value links to the page it is from. "What Claude did" unfolds the steps.*

- **Order**: the book's pages first, then the catalogues, then the web. The web is not searched before the catalogues, and not at all when they gave everything.
- **Evidence**: a value from the web is kept only if the page Claude read prints it. The row names the website and links to the page.
- **Trust**: the web fills in what is missing. In a check it can confirm a detail, and it never replaces one that is written down.
- **Limits**: 4 searches and 6 pages for one book, inside the same cost limit, which is now at least $1.
- **Feedback**: the line names the step under way ("Searching the web for …", "Reading example.org"). The steps done are listed under it, and stay behind "What Claude did" once the suggestions are shown.

## Journey 4: an EPUB

The row makes an EPUB with the built-in converter when it can, and opens today's Restore page when it takes Claude.

1. "Make one" converts with the built-in converter. It is free and takes seconds; the row becomes the file, and an AZW3 is added with it.
2. "Make one with Claude…" opens the Restore page, which says what would be done, the pages to send, the estimate and the amount at which it stops.
3. It runs as Restore does today: a sample of 10 pages first, ending there if the book would not come out well, otherwise to the end.
4. It adds the EPUB and, new, an AZW3 made from it.

![Today's Restore page, opened from the row: what it does, what it costs, and one button](fix-a-book/epub.png)

*Step 2: the Restore page, as today, reached from the row.*

What can go wrong:

- **The EPUB came out badly** (no chapters, lines ending mid-sentence): the EPUB row gains "Make it again with Claude…". The new EPUB takes the old one's place, and Activity can put the old one back.
- **Claude ends after the sample**: only those pages are paid for, and nothing is added.
- **A format nothing here reads**, such as MOBI without calibre: the row says so and offers nothing.

## Journey 5: checking the details

The gaps above are things a book lacks. A book can also have details that are wrong: a title that came from a file name, an author written surname first, the year of another edition. Nothing on the page can tell, so this one is asked for. It lives beside the Details heading of "Edit book".

![The edit page with "Check details with Claude · about $0.12" beside the Details heading](fix-a-book/check.png)

The first and last pages are read, as for suggested details, and the book is looked up by the ISBN it prints. What agrees is one sentence. What differs is a row each, with where the value is from and what it would replace.

![What the check found, above the form: four values that differ, unticked, and an ISBN for the empty field, ticked](fix-a-book/check-found.png)

- **A value for an empty field is ticked. One that replaces what is written down is not.** Overruling what the owner typed is a choice; "Tick all" makes it in one press.
- **What is written down is replaced only on the word of the book**: a page that prints the value, or a catalogue record found by an ISBN that a page prints. A record found by title and author may be another edition, and is not enough.
- **The description and the categories are never questioned.** They are filled in when empty and otherwise left alone. Categories are Claude's own choice, from the library's categories first.

"Use N details in the form" puts the ticked values into the form and saves nothing. Each changed field is marked and says what it held and where the new value is from. "Take them out" undoes all of them; "Save changes" is the form's own button.

![The form with five values from the check, each marked and with what it was](fix-a-book/check-applied.png)

When nothing differs the heading says so ("The title, author and language match the book.") and offers "Check again".

The screenshots are of the application running against its stand-in for the model, which reads one page.

## How it is built

- **Checks** are functions from a book and its files to its gaps, in `internal/fix`. `GET /api/books/{id}/gaps` gives the result to admins, with what suggesting details would cost. Nothing is stored and no list is kept.
- **Cover** reuses `internal/covers` and the `CoverFinder` dialog, with the fields folded and the first result chosen.
- **Details** follow `internal/restore`: a session on docker-agent with five tools: `read_pages`, `search_catalogues`, `search_web`, `read_web_page` and `suggest_details`. Every suggestion names its source, a page that was shown, a catalogue record or a page of the web, and code checks it against that source. `POST /api/books/{id}/details/suggest` starts the job, which ends with the suggestions; saving them is an ordinary `PATCH /api/books/{id}`. Catalogues (Open Library, Google Books) are in `internal/catalogue`. Pages are read from a PDF, or failing that from the first and last documents of an EPUB; other formats go by the catalogues.
- **The web** is searched with Anthropic's web search tool, on the same API key, in `internal/restore/research.go`. Pages are fetched by the server itself in `internal/web`, which connects to public addresses only. The job reports each step as progress, which the page polls.
- **The check** is the same session with a second set of rules: `POST /api/books/{id}/details/check`. It may suggest a value for a detail the book has, under the evidence rule above, and reports the details it found to be right. The form holds what is chosen until it is saved.
- **EPUB** is today's convert and restore. "Make one" converts to EPUB and then to AZW3; restore adds an AZW3 too.
- **Undo** is the "Undo" in the notice after a cover or details change. It puts back what the page had before the change.

## What is not built yet

- **"Put back" in Activity for 30 days.** Undo lasts as long as its notice, about twelve seconds. After that the change is taken back by hand.
- **"Make it again with Claude…"** for an EPUB that came out badly. Nothing judges a conversion yet; "Restore…" on the edit page does the same by hand.

## Decisions to take

The journeys assume the first answer to each.

| Question | Assumed | The alternative |
| --- | --- | --- |
| Is a small cover prompted for, or only a missing one? | Both, under 300 pixels on the shorter side | Only a missing one; a small cover is changed from "Edit book" |
| Is the source of each suggestion shown, or a hover away? | Shown, in small type | On hover, which makes the list plainer and the sources harder to find |
| Does Claude ever write a description? | No. Blurb, catalogue or a web page that prints it | Offer one, marked as written by Claude and unticked |
| Are categories suggested? | Yes: the library's own first, a new one when none fits | Only ones the library already has |
| Can a prompt be switched off for a book? | No. It is one line and is left alone | "Do not suggest for this book" inside the cover dialog |
| Does "Make one with Claude…" take sources other than PDF? | No, PDF only at first, as Restore | Word documents next; MOBI needs a reader first |
| How long is what a change replaced kept? | 30 days | Until the next sync, or for ever |

Left for later, on purpose: a list of the books with gaps, fixing several books at once, fixing everything in one book with one press, checking books with Claude as they are added, repairing the inside of an EPUB that opens, duplicates and editions.
