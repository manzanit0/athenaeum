import { type FormEvent, useEffect, useState } from "react";
import {
  api,
  type Book,
  type DetailField,
  type DetailsOutlook,
  type Metadata,
  type SuggestedDetails,
  type Suggestion,
  suggestedDetailsOf,
} from "./api";
import { count, dollars, languageName, publishedOn, sentence, splitList } from "./format";
import { useNotices } from "./notices";
import { Button, Field } from "./ui";

/** How often a running search for details is asked how far it has come, in milliseconds. */
const pollInterval = 800;

/** What each detail is called beside its suggested value. */
const fieldNames: Record<DetailField, string> = {
  title: "Title",
  authors: "Author",
  publisher: "Publisher",
  published: "Published",
  language: "Language",
  isbn: "ISBN",
  description: "Description",
};

/** Writes the value of a detail the way the book page shows it. */
function shown(field: DetailField, value: string): string {
  switch (field) {
    case "published":
      return publishedOn(value) || value;
    case "language":
      return languageName(value);
    default:
      return value;
  }
}

/** Builds the part of the metadata that the given suggestions fill in. */
function chosenDetails(suggestions: Suggestion[]): Partial<Metadata> {
  const out: Partial<Metadata> = {};
  for (const { field, value } of suggestions) {
    if (field === "authors") {
      out.authors = splitList(value);
    } else {
      out[field] = value;
    }
  }
  return out;
}

/** Returns the values the book has now for the details the given suggestions fill in. */
function currentDetails(book: Book, suggestions: Suggestion[]): Partial<Metadata> {
  const out: Partial<Metadata> = {};
  for (const { field } of suggestions) {
    if (field === "authors") {
      out.authors = book.authors;
    } else {
      out[field] = book[field];
    }
  }
  return out;
}

/** Where looking up the details of a book stands. */
type Phase = "idle" | "key" | "reading" | "found" | "none";

/**
 * The offer to look up the details of a book that has few, and what
 * came of it. It is one quiet link until it is pressed. The book is
 * then read and looked up in the catalogues, and what was found is
 * listed where the details go, each value with where it is from and all
 * of them ticked, so that one press saves them. Nothing is saved before
 * that, and the notice that follows takes it back.
 *
 * With lead, the link ends that sentence; without, it stands alone.
 */
export function SuggestDetails({
  book,
  outlook,
  lead,
  onChanged,
  onKeySaved,
}: {
  book: Book;
  outlook: DetailsOutlook;
  lead?: string;
  onChanged: (book: Book) => void;
  onKeySaved: () => void;
}) {
  const { notify, attempt } = useNotices();
  const [phase, setPhase] = useState<Phase>("idle");
  const [jobId, setJobId] = useState<number>();
  const [found, setFound] = useState<SuggestedDetails>();
  const [skipped, setSkipped] = useState<DetailField[]>([]);
  const [key, setKey] = useState("");

  // A search that was started before the page was opened is picked up where it is.
  useEffect(() => {
    let current = true;
    api
      .jobs()
      .then((jobs) => {
        const running = jobs.find((job) => job.kind === "details" && job.status === "running" && job.book_id === book.id);
        if (current && running) {
          setJobId(running.id);
          setPhase("reading");
        }
      })
      .catch(() => undefined);
    return () => {
      current = false;
    };
  }, [book.id]);

  useEffect(() => {
    if (jobId === undefined) {
      return;
    }
    let current = true;
    const timer = window.setInterval(async () => {
      const job = await api.job(jobId).catch(() => undefined);
      if (!current || !job || job.status === "running") {
        return;
      }
      window.clearInterval(timer);
      setJobId(undefined);
      const details = suggestedDetailsOf(job);
      if (!details) {
        notify(sentence(job.error) || "The details could not be looked up.", "error");
        setPhase("idle");
        return;
      }
      setFound(details);
      setSkipped([]);
      setPhase(details.suggestions.length > 0 ? "found" : "none");
    }, pollInterval);
    return () => {
      current = false;
      window.clearInterval(timer);
    };
  }, [jobId]);

  const start = () => {
    if (!outlook.configured) {
      setPhase("key");
      return;
    }
    attempt(async () => {
      const job = await api.suggestDetails(book.id);
      setJobId(job.id);
      setPhase("reading");
    });
  };
  const saveKey = (event: FormEvent) => {
    event.preventDefault();
    attempt(async () => {
      await api.saveModelKey(key);
      setKey("");
      setPhase("idle");
      onKeySaved();
    });
  };
  const chosen = found?.suggestions.filter((suggestion) => !skipped.includes(suggestion.field)) ?? [];
  const save = () =>
    attempt(async () => {
      const before = currentDetails(book, chosen);
      onChanged(await api.updateBook(book.id, chosenDetails(chosen)));
      setPhase("idle");
      notify(`Saved ${count(chosen.length, "detail")}`, "success", () =>
        attempt(async () => {
          onChanged(await api.updateBook(book.id, before));
          notify("The details are as they were");
        }),
      );
    });

  if (phase === "found" && found) {
    const where = found.found.length > 0 ? ` and found in ${found.found.join(" and ")}` : "";
    return (
      <section aria-label="Suggested details" className="mb-10 max-w-[62ch]">
        <p className="text-soft">
          {found.pages > 0 ? `Read from ${count(found.pages, "page")} of the book${where}.` : `Looked up${where || " in the catalogues"}.`}{" "}
          Nothing is saved yet.
        </p>
        <ul className="mt-3 divide-y divide-rule border-y border-rule">
          {found.suggestions.map((suggestion) => (
            <li key={suggestion.field}>
              <label className="grid cursor-pointer grid-cols-[1.25rem_6.5rem_minmax(0,1fr)] items-baseline gap-x-3 py-3">
                <input
                  type="checkbox"
                  className="translate-y-0.5 accent-ink"
                  checked={!skipped.includes(suggestion.field)}
                  onChange={(event) =>
                    setSkipped(
                      event.target.checked
                        ? skipped.filter((field) => field !== suggestion.field)
                        : [...skipped, suggestion.field],
                    )
                  }
                />
                <span className="text-soft">{fieldNames[suggestion.field]}</span>
                <span className="min-w-0">
                  <span className={suggestion.field === "description" ? "line-clamp-4 whitespace-pre-line" : ""}>
                    {shown(suggestion.field, suggestion.value)}
                  </span>
                  <span className="mt-0.5 block text-[0.87rem] text-soft">
                    {suggestion.source}
                    {suggestion.replaces && ` · Instead of “${suggestion.replaces}”`}
                  </span>
                </span>
              </label>
            </li>
          ))}
        </ul>
        <div className="mt-4 flex flex-wrap items-center gap-4">
          <Button variant="primary" onClick={save} disabled={chosen.length === 0}>
            Save {count(chosen.length, "detail")}
          </Button>
          <Button variant="quiet" onClick={() => setPhase("idle")}>
            Discard
          </Button>
        </div>
      </section>
    );
  }

  return (
    <div className="mb-10 max-w-[62ch]">
      <p className="text-soft">
        {lead && `${lead} `}
        {phase === "reading" && <span role="status">Reading the book…</span>}
        {phase === "none" && <span role="status">Nothing was found in the book or the catalogues.</span>}
        {(phase === "idle" || phase === "key") && (
          <button
            type="button"
            onClick={start}
            className="rounded-sm text-ink underline underline-offset-4 hover:text-ribbon-deep"
          >
            Suggest details with Claude
          </button>
        )}
        {phase === "idle" && outlook.configured && ` · about ${dollars((outlook.cost_low + outlook.cost_high) / 2)}`}
      </p>
      {phase === "key" && (
        <form onSubmit={saveKey} className="mt-4 flex max-w-[34rem] flex-wrap items-end gap-3">
          <Field
            label="Anthropic API key"
            hint="Needed once. It is kept encrypted with this library."
            type="password"
            autoComplete="off"
            value={key}
            onChange={(event) => setKey(event.target.value)}
            className="min-w-[16rem] flex-1"
          />
          <Button type="submit" disabled={!key.trim()} className="mb-[1.55rem]">
            Save the key
          </Button>
        </form>
      )}
    </div>
  );
}
