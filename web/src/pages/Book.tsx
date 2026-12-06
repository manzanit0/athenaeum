import { type FormEvent, Fragment, type ReactNode, useEffect, useId, useRef, useState } from "react";
import {
  api,
  type Book,
  coverUrl,
  type DetailField,
  type DetailsOutlook,
  type DeviceStatus,
  downloadUrl,
  type Gaps,
  type Metadata,
  type SuggestedDetails,
  type Suggestion,
  warningsOf,
} from "../api";
import { CategoryPicker } from "../CategoryPicker";
import { Cover } from "../Cover";
import { CoverFinder } from "../CoverFinder";
import { categoriesOf, fieldNames, KeyForm, readFrom, shownDetail, SuggestDetails, SuggestionList, Trail, useDetailsJob } from "../Gaps";
import { byline, bytes, count, dollars, languageName, monthNames, publishedOn, splitList } from "../format";
import { useLoad } from "../hooks";
import { useNotices } from "../notices";
import { Link, navigate } from "../router";
import { useAdmin } from "../session";
import { blank, shelfHref, viewHref } from "../shelf";
import { usable, useSystem } from "../system";
import { Button, buttonClass, Confirm, Field, markedClass, Problem, Section, TextArea } from "../ui";

/** Stands in for asking what a book is missing when nothing is offered for it. */
const noGaps = async (): Promise<Gaps | undefined> => undefined;

/** Stands in for asking about the Kindle when the person may not use it. */
const noDevice = async (): Promise<DeviceStatus | undefined> => undefined;

/** The metadata form values, with lists held as comma separated text. */
interface Draft {
  title: string;
  authors: string;
  series: string;
  seriesIndex: string;
  publisher: string;
  language: string;
  isbn: string;
  year: string;
  month: string;
  day: string;
  description: string;
}

/** Builds the form values for a book. */
function draftOf(book: Book): Draft {
  return {
    title: book.title,
    authors: book.authors.join(", "),
    series: book.series,
    seriesIndex: book.series_index ? String(book.series_index) : "",
    publisher: book.publisher,
    language: book.language,
    isbn: book.isbn,
    year: book.published.split("-")[0] ?? "",
    month: String(Number(book.published.split("-")[1] ?? "") || ""),
    day: String(Number(book.published.split("-")[2] ?? "") || ""),
    description: book.description,
  };
}

/** Returns the form values that hold the given detail with the given value. */
function draftPart(field: DetailField, value: string): Partial<Draft> {
  if (field !== "published") {
    return { [field]: value };
  }
  const [year = "", month = "", day = ""] = value.split("-");
  return { year, month: String(Number(month) || ""), day: String(Number(day) || "") };
}

/** A value the check of the details put into the form: what the field held before, and where the value is from. */
interface Applied {
  before: Partial<Draft>;
  note: string;
  /** The categories the book was filed under before, when the value is its categories. */
  tags?: string[];
}

/** Says which details the check found to be right, as a sentence, or nothing when there are none. */
function matchSentence(matches: DetailField[]): string {
  const names = matches.map((field) => fieldNames[field].toLowerCase());
  if (names.length === 0) {
    return "";
  }
  const list = names.length === 1 ? names[0] : `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
  return `The ${list} ${names.length === 1 ? "matches" : "match"} the book.`;
}

/**
 * Says what is wrong with the publication date in the form, if anything.
 * A year alone is a date, and so is a year with a month.
 */
function dateProblem(draft: Draft): string {
  const [year, month, day] = [draft.year, draft.month, draft.day].map(Number);
  if (!draft.year) {
    return draft.month || draft.day ? "The publication date must include a year." : "";
  }
  if (draft.year.length !== 4) {
    return "Write the year with four digits.";
  }
  if (!draft.day) {
    return "";
  }
  if (!draft.month) {
    return "The publication date must include a month before a day.";
  }
  const date = new Date(Date.UTC(year, month - 1, day));
  return date.getUTCMonth() === month - 1 && day > 0 ? "" : "The publication date must be a real date.";
}

/** Converts form values and the chosen categories back into metadata. */
function metadataOf(draft: Draft, tags: string[]): Metadata {
  return {
    title: draft.title.trim(),
    authors: splitList(draft.authors),
    series: draft.series.trim(),
    series_index: Number(draft.seriesIndex) || 0,
    publisher: draft.publisher.trim(),
    language: draft.language.trim(),
    isbn: draft.isbn.trim(),
    tags,
    published: [draft.year, draft.month.padStart(2, "0"), draft.day.padStart(2, "0")]
      .slice(0, draft.day && draft.month ? 3 : draft.month ? 2 : 1)
      .join("-"),
    description: draft.description.trim(),
  };
}

/**
 * The publication date as three parts, of which only the year is needed:
 * the year typed in digits, the month chosen by name, so that it is never
 * taken for the day, and the day, which waits for a month.
 */
function PublishedField({
  draft,
  problem,
  note = "",
  onChange,
}: {
  draft: Draft;
  problem: string;
  note?: string;
  onChange: (part: Partial<Draft>) => void;
}) {
  const id = useId();
  const digits = (value: string, most: number) => value.replace(/\D/g, "").slice(0, most);
  const part = "rounded-sm border bg-sheet px-3 py-2 focus:border-ink focus:outline-none focus:ring-2 focus:ring-ribbon/40";
  const edge = problem ? "border-ribbon" : "border-rule";
  const label = "mb-1 block text-[0.87rem] text-soft";
  return (
    <fieldset className="min-w-0 sm:col-span-6" aria-describedby={`${id}-hint`}>
      <legend className="mb-1 font-medium">Published</legend>
      <div className="flex gap-2">
        <div>
          <label htmlFor={`${id}-year`} className={label}>
            Year
          </label>
          <input
            id={`${id}-year`}
            inputMode="numeric"
            autoComplete="off"
            placeholder="2019"
            value={draft.year}
            onChange={(event) => onChange({ year: digits(event.target.value, 4) })}
            className={`${part} ${note && !problem ? markedClass : edge} w-[5.25rem]`}
          />
        </div>
        <div className="min-w-0 w-[11rem]">
          <label htmlFor={`${id}-month`} className={label}>
            Month
          </label>
          <select
            id={`${id}-month`}
            value={draft.month}
            onChange={(event) => onChange({ month: event.target.value, ...(event.target.value ? {} : { day: "" }) })}
            className={`${part} ${edge} w-full`}
          >
            <option value="">Not known</option>
            {monthNames().map((name, index) => (
              <option key={name} value={String(index + 1)}>
                {name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor={`${id}-day`} className={label}>
            Day
          </label>
          <input
            id={`${id}-day`}
            inputMode="numeric"
            autoComplete="off"
            disabled={!draft.month}
            value={draft.day}
            onChange={(event) => onChange({ day: digits(event.target.value, 2) })}
            className={`${part} ${edge} w-[3.75rem] disabled:opacity-45`}
          />
        </div>
      </div>
      {problem ? (
        <p id={`${id}-hint`} role="alert" className="mt-1 text-[0.87rem] text-ribbon-deep">
          {problem}
        </p>
      ) : (
        <p id={`${id}-hint`} className="mt-1 text-[0.87rem] text-soft">
          {note || "The year alone is enough."}
        </p>
      )}
    </fieldset>
  );
}

/**
 * The form that edits a book's metadata. It tells its page whether it
 * holds changes that have not been saved.
 *
 * Beside its heading it offers to check the details against the book:
 * the first and last pages are read and the book is looked up, and
 * what differs is listed above the form, each value with where it is
 * from. The ones that are ticked go into the form, marked and with
 * what they took the place of, and are saved or dropped with the rest
 * of the form. Values for empty fields start ticked; values that would
 * replace what is written down do not. outlook says what the check
 * would cost, and is missing while that is not known.
 */
function DetailsForm({
  book,
  outlook,
  onSaved,
  onDirty,
  onKeySaved,
}: {
  book: Book;
  outlook?: DetailsOutlook;
  onSaved: (book: Book) => void;
  onDirty: (dirty: boolean) => void;
  onKeySaved: () => void;
}) {
  const { notify, attempt } = useNotices();
  const [draft, setDraft] = useState(() => draftOf(book));
  const [saving, setSaving] = useState(false);
  const [tags, setTags] = useState(book.tags);
  const [checked, setChecked] = useState(false);
  const problem = dateProblem(draft);
  const library = useLoad(() => api.facets(blank), [book]);
  const dirty = JSON.stringify([draft, tags]) !== JSON.stringify([draftOf(book), book.tags]);
  // What the check found, until it is put into the form or discarded.
  const [found, setFound] = useState<SuggestedDetails>();
  const [skipped, setSkipped] = useState<DetailField[]>([]);
  // What the check said when it found nothing to change.
  const [verdict, setVerdict] = useState("");
  const [asking, setAsking] = useState(false);
  const [applied, setApplied] = useState<Partial<Record<DetailField, Applied>>>({});
  const check = useDetailsJob(book.id, "check", (details, trouble) => {
    if (!details) {
      notify(trouble || "The details could not be checked.", "error");
      return;
    }
    if (details.suggestions.length === 0) {
      setVerdict(matchSentence(details.matches) || "Nothing in the book, the catalogues or on the web could be checked against.");
      return;
    }
    setFound(details);
    setSkipped(details.suggestions.filter((suggestion) => suggestion.replaces).map((suggestion) => suggestion.field));
  });
  useEffect(() => {
    setDraft(draftOf(book));
    setTags(book.tags);
    setApplied({});
  }, [book]);
  const startCheck = () => {
    if (!outlook?.configured) {
      setAsking(true);
      return;
    }
    setVerdict("");
    setFound(undefined);
    attempt(async () => check.follow(await api.checkDetails(book.id)));
  };
  const chosen = found?.suggestions.filter((suggestion) => !skipped.includes(suggestion.field)) ?? [];
  const use = (suggestions: Suggestion[]) => {
    let next = draft;
    const marks = { ...applied };
    for (const { field, value, source, replaces } of suggestions) {
      // Categories are kept beside the form values, and are put back the same way.
      if (field === "categories") {
        marks[field] = { before: {}, note: `Was empty · ${source}`, tags: marks[field]?.tags ?? tags };
        setTags(categoriesOf(value));
        continue;
      }
      const part = draftPart(field, value);
      const before = Object.fromEntries(Object.keys(part).map((key) => [key, next[key as keyof Draft]])) as Partial<Draft>;
      const was = replaces ? `Was “${shownDetail(field, replaces)}”` : "Was empty";
      marks[field] = { before: marks[field]?.before ?? before, note: `${was} · ${source}` };
      next = { ...next, ...part };
    }
    setDraft(next);
    setApplied(marks);
    setFound(undefined);
  };
  const takeOut = () => {
    setDraft(Object.values(applied).reduce((next, mark) => ({ ...next, ...mark.before }), draft));
    if (applied.categories?.tags) {
      setTags(applied.categories.tags);
    }
    setApplied({});
  };
  const marks = Object.keys(applied).length;
  const mark = (field: DetailField, hint?: string) => ({ marked: Boolean(applied[field]), hint: applied[field]?.note ?? hint });
  const aside = check.running ? (
    <span role="status">{check.progress?.now ?? "Reading the book"}…</span>
  ) : marks > 0 ? (
    <>
      {count(marks, "detail")} from the check, not saved yet ·{" "}
      <button type="button" onClick={takeOut} className="rounded-sm text-ink underline underline-offset-4 hover:text-ribbon-deep">
        Take them out
      </button>
    </>
  ) : found ? null : (
    <>
      {verdict && <span role="status">{verdict} </span>}
      {outlook && (
        <>
          <button type="button" onClick={startCheck} className="rounded-sm text-ink underline underline-offset-4 hover:text-ribbon-deep">
            {verdict ? "Check again" : "Check details with Claude"}
          </button>
          {outlook.configured && !verdict && ` · about ${dollars((outlook.cost_low + outlook.cost_high) / 2)}`}
        </>
      )}
    </>
  );
  useEffect(() => onDirty(dirty), [dirty]);
  const bind = (key: keyof Draft) => ({
    value: draft[key],
    onChange: (event: { target: { value: string } }) => setDraft({ ...draft, [key]: event.target.value }),
  });
  const save = async (event: FormEvent) => {
    event.preventDefault();
    setChecked(true);
    if (problem) {
      return;
    }
    setSaving(true);
    await attempt(async () => {
      onSaved(await api.updateBook(book.id, metadataOf(draft, tags)));
      notify("Changes saved");
    });
    setSaving(false);
  };
  return (
    <Section title="Details" aside={aside && <p className="text-[0.93rem] text-soft">{aside}</p>}>
      {asking && !outlook?.configured && (
        <div className="mb-8">
          <KeyForm
            onSaved={() => {
              setAsking(false);
              onKeySaved();
            }}
          />
        </div>
      )}
      {found && (
        <section aria-label="What the check found" className="mb-9 max-w-[62ch]">
          <p className="text-soft">
            {readFrom(found)} {matchSentence(found.matches)} Nothing is changed yet.
          </p>
          <SuggestionList suggestions={found.suggestions} skipped={skipped} onSkipped={setSkipped} />
          <Trail steps={found.steps} />
          <div className="mt-4 flex flex-wrap items-center gap-4">
            <Button variant="primary" onClick={() => use(chosen)} disabled={chosen.length === 0}>
              Use {count(chosen.length, "detail")} in the form
            </Button>
            {skipped.length > 0 && (
              <Button variant="quiet" onClick={() => setSkipped([])}>
                Tick all
              </Button>
            )}
            <Button variant="quiet" onClick={() => setFound(undefined)}>
              Discard
            </Button>
          </div>
        </section>
      )}
    <form onSubmit={save} className="grid gap-x-5 gap-y-4 sm:grid-cols-6">
      <Field label="Title" required className="sm:col-span-6" {...bind("title")} {...mark("title")} />
      <Field label="Authors" className="sm:col-span-6" {...bind("authors")} {...mark("authors", "Separate several authors with commas.")} />
      <Field label="Series" className="sm:col-span-4" {...bind("series")} />
      <Field label="Number in series" inputMode="decimal" className="sm:col-span-2" {...bind("seriesIndex")} />
      <Field label="Publisher" className="sm:col-span-6" {...bind("publisher")} {...mark("publisher")} />
      <PublishedField
        draft={draft}
        problem={checked ? problem : ""}
        note={applied.published?.note}
        onChange={(part) => setDraft({ ...draft, ...part })}
      />
      <Field label="Language" placeholder="en" className="sm:col-span-2" {...bind("language")} {...mark("language")} />
      <Field label="ISBN" className="sm:col-span-4" {...bind("isbn")} {...mark("isbn")} />
      <CategoryPicker value={tags} known={library.data?.tags ?? []} onChange={setTags} />
      {applied.categories && <p className="-mt-3 text-[0.87rem] text-soft sm:col-span-6">{applied.categories.note}</p>}
      <TextArea label="Description" className="sm:col-span-6" {...bind("description")} {...mark("description")} />
      <div className="sm:col-span-6">
        <Button type="submit" variant="primary" disabled={saving}>
          {saving ? "Saving…" : "Save changes"}
        </Button>
      </div>
    </form>
    </Section>
  );
}

/**
 * What is known about a book, as text: its description and the details
 * that are filled in. When the details are worth looking up, suggest
 * is the offer to: it ends the sentence that says nothing is known, or
 * follows what is.
 */
function About({ book, suggest }: { book: Book; suggest?: (lead?: string) => ReactNode }) {
  const series = book.series && book.series_index ? `${book.series}, book ${book.series_index}` : book.series;
  const facts = [
    ["Series", series],
    ["Publisher", book.publisher],
    ["Published", publishedOn(book.published)],
    ["Language", book.language && languageName(book.language)],
    ["ISBN", book.isbn],
  ].filter(([, value]) => value);
  if (!book.description && facts.length === 0) {
    return suggest ? (
      suggest(nothingKnown)
    ) : (
      <p className="mb-10 text-soft">{nothingKnown}</p>
    );
  }
  return (
    <>
    <div className={suggest ? "mb-6" : "mb-10"}>
      {book.description && (
        <p className="max-w-[62ch] whitespace-pre-line text-[1.06rem] leading-relaxed">{book.description}</p>
      )}
      {facts.length > 0 && (
        <dl className={`grid max-w-[62ch] grid-cols-[7.5rem_minmax(0,1fr)] gap-y-1.5 ${book.description ? "mt-6" : ""}`}>
          {facts.map(([name, value]) => (
            <Fragment key={name}>
              <dt className="text-soft">{name}</dt>
              <dd>{value}</dd>
            </Fragment>
          ))}
        </dl>
      )}
    </div>
    {suggest?.()}
    </>
  );
}

/** What the page says of a book with no description and no details. */
const nothingKnown = "Nothing has been written down about this book yet.";

/**
 * What to do with the files the library only keeps. A Pages document
 * is one: only the Pages app opens it, so that is where it is turned
 * into a file the library can read, convert and send to the Kindle.
 */
function KeptNote({ formats }: { formats: string[] }) {
  const names = formats.map((format) => format.toUpperCase()).join(" and ");
  return (
    <p className="mt-3 max-w-[62ch] text-[0.9rem] text-soft">
      The {names} file is kept as it is: it can be downloaded, but not read here, converted or sent to the Kindle.
      {formats.includes("pages") &&
        " To get a file that can, open it in the Pages app, export it as EPUB or Word, and add that file to this book."}
    </p>
  );
}

/**
 * The list of a book's files, each of which can be downloaded. While
 * the book is being edited, files can also be removed, converted and
 * added. A book that has no EPUB, and files one can be made from, says
 * so in a last row that offers to make one: epub says how.
 */
function Files({
  book,
  editing,
  epub = "",
  onChanged,
}: {
  book: Book;
  editing: boolean;
  epub?: Gaps["epub"];
  onChanged: (book?: Book) => void;
}) {
  const system = useSystem();
  const { notify, track, attempt } = useNotices();
  const builtIn = (target: string) =>
    book.formats.some((file) => system.native_conversions[file.format]?.includes(target));
  const kept = book.formats.filter((file) => system.kept_formats.includes(file.format));
  const targets = system.output_formats.filter(
    (format) =>
      usable(book, system) &&
      !book.formats.some((f) => f.format === format) &&
      (system.can_convert || builtIn(format)),
  );
  const [target, setTarget] = useState("");
  const chosen = targets.includes(target) ? target : (targets[0] ?? "");
  const hasPDF = book.formats.some((file) => file.format === "pdf");
  // Set once a conversion has failed because the pages of the PDF are pictures.
  const [scanned, setScanned] = useState(false);

  const convert = () =>
    attempt(async () => {
      const job = await api.convert(book.id, chosen);
      track(job, {
        done: (finished) => {
          const left = warningsOf(finished).length;
          const note = left > 0 ? `, with ${count(left, "thing")} left out. Activity has the list` : "";
          return `Converted to ${chosen.toUpperCase()}${note}`;
        },
        onDone: (finished) => {
          setScanned(finished.status === "failed" && finished.error.includes("look like scans"));
          onChanged();
        },
      });
    });
  // How the missing EPUB is made: by the language model once converting has found the pages to be scans.
  const how = epub && scanned ? "restore" : epub;
  const [making, setMaking] = useState(false);
  const make = () =>
    attempt(async () => {
      setMaking(true);
      const job = await api.convert(book.id, "epub");
      track(job, {
        done: "Made an EPUB",
        onDone: async (finished) => {
          setScanned(finished.status === "failed" && finished.error.includes("look like scans"));
          onChanged();
          if (finished.status !== "done" || book.formats.some((file) => file.format === "azw3")) {
            setMaking(false);
            return;
          }
          // The Kindle wants an AZW3, so one is made from the new EPUB.
          await attempt(async () =>
            track(await api.convert(book.id, "azw3"), { done: "Made an AZW3 for the Kindle", onDone: () => onChanged() }),
          );
          setMaking(false);
        },
      });
    }).then((started) => started || setMaking(false));
  const remove = (format: string) =>
    attempt(async () => {
      onChanged(await api.deleteFormat(book.id, format));
      notify(`Removed the ${format.toUpperCase()} file`);
    });
  const add = (files: File[]) =>
    attempt(async () => {
      onChanged(await api.addFormat(book.id, files));
      notify("File added");
    });

  return (
    <Section title="Files">
      {book.formats.length === 0 && <p className="text-soft">This book has no files yet.</p>}
      <ul className="divide-y divide-rule border-y border-rule">
        {book.formats.map((file) => (
          <li key={file.format} className="flex flex-wrap items-center gap-x-5 gap-y-1 py-3">
            <span className="w-14 font-semibold">{file.format.toUpperCase()}</span>
            <span className="min-w-0 flex-1 truncate text-soft">{file.filename}</span>
            <span className="text-soft tabular-nums">{bytes(file.size)}</span>
            <a
              href={downloadUrl(book, file.format)}
              aria-label={`Download ${file.format.toUpperCase()}`}
              className="underline underline-offset-4 hover:text-ribbon-deep"
            >
              Download
            </a>
            {editing && (
              <Button variant="quiet" aria-label={`Remove ${file.format.toUpperCase()}`} onClick={() => remove(file.format)}>
                Remove
              </Button>
            )}
          </li>
        ))}
        {!editing && how && (
          <li className="flex flex-wrap items-center gap-x-5 gap-y-1 py-3">
            <span className="w-14 font-semibold text-soft">EPUB</span>
            <span className="min-w-0 flex-1 text-soft">{making ? "Being made…" : "None yet."}</span>
            {how === "convert" && !making && (
              <button type="button" onClick={make} className="rounded-sm underline underline-offset-4 hover:text-ribbon-deep">
                Make one
              </button>
            )}
            {how === "restore" && (
              <Link to={`/books/${book.id}/restore`} className="underline underline-offset-4 hover:text-ribbon-deep">
                Make one with Claude…
              </Link>
            )}
          </li>
        )}
      </ul>
      {kept.length > 0 && <KeptNote formats={kept.map((file) => file.format)} />}
      {editing && (
        <>
          <div className="mt-5 flex flex-wrap items-end gap-x-8 gap-y-4">
            <div>
              <label htmlFor="convert-target" className="mb-1 block font-medium">
                Convert to
              </label>
              <div className="flex gap-2">
                <select
                  id="convert-target"
                  value={chosen}
                  onChange={(event) => setTarget(event.target.value)}
                  disabled={targets.length === 0}
                  className="rounded-sm border border-rule bg-sheet px-3 py-2"
                >
                  {targets.map((format) => (
                    <option key={format} value={format}>
                      {format.toUpperCase()}
                    </option>
                  ))}
                </select>
                <Button onClick={convert} disabled={!chosen || book.formats.length === 0}>
                  Convert
                </Button>
              </div>
            </div>
            <label className={`${buttonClass()} cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ribbon`}>
              Add a file
              <input
                type="file"
                className="sr-only"
                accept={system.import_formats.map((format) => `.${format}`).join(",")}
                onChange={(event) => {
                  add(Array.from(event.target.files ?? []));
                  event.target.value = "";
                }}
              />
            </label>
            {hasPDF && (
              <Link
                to={`/books/${book.id}/restore`}
                className="py-2 font-medium underline underline-offset-4 hover:text-ribbon-deep"
              >
                Restore…
              </Link>
            )}
          </div>
          {scanned && (
            <div className="mt-4">
              <Problem>
                This PDF could not be converted: its pages are scans.{" "}
                <Link to={`/books/${book.id}/restore`} className="font-medium underline underline-offset-4">
                  Restore it into text
                </Link>
              </Problem>
            </div>
          )}
          {!system.can_convert && system.version && (
            <p className="mt-3 max-w-[62ch] text-[0.9rem] text-soft">
              EPUB and AZW3 convert to each other, and PDF and Word documents to EPUB or AZW3, without anything
              else installed. Other conversions need calibre's ebook-convert, which was not found on this machine.
              The Docker image includes it.
            </p>
          )}
        </>
      )}
    </Section>
  );
}

/**
 * The cover of a book with the actions that apply to the whole book. A
 * book that has files opens for reading from its cover, which says so
 * under the pointer, on keyboard focus and always on touch screens.
 * Changing the cover and deleting the book wait for the book to be
 * edited, except that a book whose cover is missing or too small to
 * tell says so under it with a link that finds one: gap says which.
 */
function Sidebar({
  book,
  editing,
  gap = "",
  onChanged,
}: {
  book: Book;
  editing: boolean;
  gap?: Gaps["cover"];
  onChanged: (book?: Book) => void;
}) {
  const system = useSystem();
  const { notify, track, attempt } = useNotices();
  const admin = useAdmin();
  const device = useLoad(admin ? api.device : noDevice, []);
  // What a reader downloads with one press: the format most e-readers open, or else the first file.
  const handy = book.formats.find((file) => file.format === "epub") ?? book.formats[0];
  const [confirming, setConfirming] = useState(false);
  const [finding, setFinding] = useState(false);
  // The cover the book had when the search for another was opened, for taking the change back.
  const previous = useRef<Promise<Blob | undefined>>(Promise.resolve(undefined));
  const find = () => {
    previous.current = book.cover
      ? fetch(coverUrl(book))
          .then((response) => (response.ok ? response.blob() : undefined))
          .catch(() => undefined)
      : Promise.resolve(undefined);
    setFinding(true);
  };
  const putBack = (had: boolean) => () =>
    attempt(async () => {
      const image = await previous.current;
      if (had && !image) {
        throw new Error("the cover the book had could not be put back");
      }
      onChanged(image ? await api.setCover(book.id, image) : await api.removeCover(book.id));
      notify(had ? "The cover is as it was" : "Cover removed");
    });
  const connected = device.data?.connected ?? false;
  const openable = usable(book, system);

  const send = () =>
    attempt(async () => {
      const job = await api.sendToDevice(book.id);
      track(job, { done: `Sent “${book.title}” to the Kindle`, onDone: () => onChanged() });
    });
  const setCover = (file?: File) =>
    file &&
    attempt(async () => {
      onChanged(await api.setCover(book.id, file));
      notify("Cover changed");
    });
  const removeCover = () =>
    attempt(async () => {
      onChanged(await api.removeCover(book.id));
      notify("Cover removed");
    });
  const remove = () =>
    attempt(async () => {
      await api.deleteBook(book.id);
      notify(`Deleted “${book.title}”`);
      navigate(shelfHref());
    });

  return (
    <div className="mx-auto w-full max-w-[15rem] md:mx-0">
      {openable ? (
        <Link to={`/books/${book.id}/preview`} aria-label={`Read ${book.title}`} className="cover-action relative block">
          <Cover book={book} />
          <span aria-hidden className="cover-scrim absolute inset-0 rounded-l-[2px] rounded-r-[5px] bg-ink/35" />
          <span aria-hidden className="cover-cue absolute inset-0 grid place-items-center">
            <span className="rounded-sm bg-ink px-5 py-2 font-medium text-sheet shadow-[0_6px_16px_-6px_rgb(27_33_30/0.7)]">
              Read
            </span>
          </span>
        </Link>
      ) : (
        <Cover book={book} />
      )}
      {!editing && gap && (
        <p className="mt-3 text-center">
          <button
            type="button"
            onClick={find}
            className="rounded-sm text-[0.93rem] text-soft underline underline-offset-4 hover:text-ink"
          >
            {gap === "missing" ? "Find a cover" : "Find a better cover"}
          </button>
        </p>
      )}
      <div className="mt-6 flex flex-col gap-2.5">
        {admin && (
          <Button variant="primary" onClick={send} disabled={!connected || !openable}>
            Send to Kindle
          </Button>
        )}
        {!admin && handy && (
          <a href={downloadUrl(book, handy.format)} className={buttonClass("primary")}>
            Download {handy.format.toUpperCase()}
          </a>
        )}
        {!admin && openable && (
          <Link to={`/books/${book.id}/preview`} className={buttonClass()}>
            Read in the browser
          </Link>
        )}
        {device.data && !connected && (
          <p className="text-[0.87rem] text-soft">
            No Kindle is connected.{" "}
            <Link to="/kindle" className="underline underline-offset-2">
              Set it up
            </Link>
          </p>
        )}
        {editing && (
          <>
            <Button onClick={find}>Find cover online</Button>
            <label className={`${buttonClass()} cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ribbon`}>
              Upload cover
              <input
                type="file"
                accept="image/jpeg,image/png,image/gif,image/webp"
                className="sr-only"
                onChange={(event) => {
                  setCover(event.target.files?.[0]);
                  event.target.value = "";
                }}
              />
            </label>
            {book.cover && (
              <Button variant="quiet" className="self-start" onClick={removeCover}>
                Remove cover
              </Button>
            )}
            <Button variant="danger" className="mt-4" onClick={() => setConfirming(true)}>
              Delete book
            </Button>
          </>
        )}
      </div>
      {finding && (
        <CoverFinder
          book={book}
          brief={!editing}
          onClose={() => setFinding(false)}
          onChosen={(next) => {
            setFinding(false);
            onChanged(next);
            notify("Cover changed", "success", putBack(Boolean(book.cover)));
          }}
        />
      )}
      <Confirm
        open={confirming}
        title={`Delete “${book.title}”?`}
        action="Delete book"
        onCancel={() => setConfirming(false)}
        onConfirm={() => {
          setConfirming(false);
          remove();
        }}
      >
        The book and all its files are removed from the library. Copies on the Kindle stay where they are.
      </Confirm>
    </div>
  );
}

/** How many categories the top of the page lists before the rest are put behind a button. */
const categoriesShown = 6;

/**
 * The categories a book is filed under, each leading to its shelf. A
 * book that was imported with a great many lists the first few, so the
 * page still opens on the book, and the rest on request.
 */
function FiledUnder({ tags }: { tags: string[] }) {
  const [unfolded, setUnfolded] = useState(false);
  const folded = tags.length > categoriesShown + 2 && !unfolded;
  if (tags.length === 0) {
    return null;
  }
  return (
    <ul aria-label="Filed under" className="mt-3 flex flex-wrap items-center gap-2">
      {(folded ? tags.slice(0, categoriesShown) : tags).map((tag) => (
        <li key={tag}>
          <Link
            to={viewHref({ ...blank, tags: [tag] })}
            aria-label={`Books in ${tag}`}
            className="block rounded-sm border border-rule px-2.5 py-0.5 text-[0.93rem] hover:border-ink"
          >
            {tag}
          </Link>
        </li>
      ))}
      {folded && (
        <li>
          <button
            type="button"
            onClick={() => setUnfolded(true)}
            className="rounded-sm px-1 text-[0.93rem] text-soft underline underline-offset-4 hover:text-ink"
          >
            and {tags.length - categoriesShown} more
          </button>
        </li>
      )}
    </ul>
  );
}

/**
 * One book. The page says what the book is and offers what a reader
 * does with it: read it, send it to the Kindle, download a file. Its
 * details, cover and files are changed, and the book deleted, in a
 * second view of the same page, which "Edit book" opens. Saving the
 * details there comes back to the book; leaving with details unsaved
 * asks first.
 */
export function BookPage({ id, editing }: { id: number; editing: boolean }) {
  const admin = useAdmin();
  const book = useLoad(() => api.book(id), [id]);
  // What the book is missing, and what looking its details up would cost, is asked for whoever can change it.
  const asked = admin && Boolean(book.data);
  const gaps = useLoad(asked ? () => api.gaps(id) : noGaps, [id, asked, book.data?.updated_at, book.data?.formats.length]);
  // What is missing is offered only while the book is being looked at.
  const missing = asked && !editing ? gaps.data : undefined;
  const [dirty, setDirty] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const changed = (next?: Book) => (next ? book.set(next) : book.reload());
  const saved = (next: Book) => {
    book.set(next);
    setDirty(false);
    navigate(`/books/${id}`);
  };
  if (book.error) {
    return (
      <>
        <Problem>This book could not be opened: {book.error}</Problem>
        <Link to="/" className="mt-4 inline-block underline underline-offset-4">
          Back to the library
        </Link>
      </>
    );
  }
  if (!book.data) {
    return <p className="text-soft">Opening the book…</p>;
  }
  return (
    <>
      <Link to={shelfHref()} className="text-soft underline underline-offset-4 hover:text-ink">
        Back to the library
      </Link>
      <header className="mb-8 mt-3 flex flex-wrap items-end justify-between gap-x-6 gap-y-4 border-b border-rule pb-5">
        <div className="min-w-0">
          <h1 className="font-display text-[2.1rem] font-medium leading-tight tracking-[-0.01em]">{book.data.title}</h1>
          <p className="mt-1 text-[1.1rem] text-soft">
            {book.data.authors.length === 0 && byline(book.data.authors)}
            {book.data.authors.map((author, index) => (
              <Fragment key={author}>
                {index > 0 && ", "}
                <Link
                  to={viewHref({ ...blank, author })}
                  aria-label={`Books by ${author}`}
                  className="underline-offset-4 hover:text-ink hover:underline"
                >
                  {author}
                </Link>
              </Fragment>
            ))}
          </p>
          <FiledUnder tags={book.data.tags} />
        </div>
        {editing ? (
          <Link
            to={`/books/${id}`}
            className={buttonClass()}
            onClick={(event) => {
              if (dirty) {
                event.preventDefault();
                setLeaving(true);
              }
            }}
          >
            Done
          </Link>
        ) : (
          admin && (
            <Link to={`/books/${id}/edit`} className={buttonClass()}>
              Edit book
            </Link>
          )
        )}
      </header>
      <div className="grid gap-x-12 gap-y-10 md:grid-cols-[15rem_minmax(0,1fr)]">
        <Sidebar book={book.data} editing={editing} gap={missing?.cover} onChanged={changed} />
        <div className="min-w-0">
          {editing ? (
            <DetailsForm
              book={book.data}
              outlook={gaps.data?.suggest}
              onSaved={saved}
              onDirty={setDirty}
              onKeySaved={gaps.reload}
            />
          ) : (
            <About
              book={book.data}
              suggest={
                missing?.details
                  ? (lead) => (
                      <SuggestDetails
                        book={book.data!}
                        outlook={missing.suggest}
                        lead={lead}
                        onChanged={changed}
                        onKeySaved={gaps.reload}
                      />
                    )
                  : undefined
              }
            />
          )}
          <Files book={book.data} editing={editing} epub={missing?.epub} onChanged={changed} />
        </div>
      </div>
      <Confirm
        open={leaving}
        title="Leave without saving?"
        action="Discard changes"
        onCancel={() => setLeaving(false)}
        onConfirm={() => {
          setLeaving(false);
          setDirty(false);
          navigate(`/books/${id}`);
        }}
      >
        The changes to the details of this book have not been saved.
      </Confirm>
    </>
  );
}
