import { type FormEvent, useEffect, useRef, useState } from "react";
import {
  api,
  type Book,
  type DetailField,
  type DetailsOutlook,
  type DetailsProgress,
  detailsProgressOf,
  type Job,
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
export const fieldNames: Record<DetailField, string> = {
  title: "Title",
  authors: "Author",
  publisher: "Publisher",
  published: "Published",
  language: "Language",
  isbn: "ISBN",
  description: "Description",
  categories: "Categories",
};

/** Returns the categories a suggested value names. */
export function categoriesOf(value: string): string[] {
  return value
    .split(";")
    .map((name) => name.trim())
    .filter(Boolean);
}

/** Writes the value of a detail the way the book page shows it. */
export function shownDetail(field: DetailField, value: string): string {
  switch (field) {
    case "published":
      return publishedOn(value) || value;
    case "language":
      return languageName(value);
    case "categories":
      return categoriesOf(value).join(" · ");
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
    } else if (field === "categories") {
      out.tags = categoriesOf(value);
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
    } else if (field === "categories") {
      out.tags = book.tags;
    } else {
      out[field] = book[field];
    }
  }
  return out;
}

/** Where looking up the details of a book stands. */
type Phase = "idle" | "key" | "found" | "none";

/**
 * Follows the job that looks up or checks the details of a book, and
 * hands what it found, or why it failed, to onEnd. A job that was
 * started before the page was opened is picked up where it is.
 */
export function useDetailsJob(
  bookId: number,
  kind: "details" | "check",
  onEnd: (details: SuggestedDetails | undefined, problem: string) => void,
): { running: boolean; progress?: DetailsProgress; follow: (job: Job) => void } {
  const [jobId, setJobId] = useState<number>();
  const [progress, setProgress] = useState<DetailsProgress>();
  const end = useRef(onEnd);
  end.current = onEnd;

  useEffect(() => {
    let current = true;
    api
      .jobs()
      .then((jobs) => {
        const running = jobs.find((job) => job.kind === kind && job.status === "running" && job.book_id === bookId);
        if (current && running) {
          setJobId(running.id);
        }
      })
      .catch(() => undefined);
    return () => {
      current = false;
    };
  }, [bookId, kind]);

  useEffect(() => {
    if (jobId === undefined) {
      return;
    }
    let current = true;
    const timer = window.setInterval(async () => {
      const job = await api.job(jobId).catch(() => undefined);
      if (!current || !job) {
        return;
      }
      if (job.status === "running") {
        setProgress(detailsProgressOf(job));
        return;
      }
      window.clearInterval(timer);
      setJobId(undefined);
      setProgress(undefined);
      end.current(suggestedDetailsOf(job), sentence(job.error));
    }, pollInterval);
    return () => {
      current = false;
      window.clearInterval(timer);
    };
  }, [jobId]);

  return { running: jobId !== undefined, progress, follow: (job) => setJobId(job.id) };
}

/** Asks for the key of the language model, which is needed once. */
export function KeyForm({ onSaved }: { onSaved: () => void }) {
  const { attempt } = useNotices();
  const [key, setKey] = useState("");
  const save = (event: FormEvent) => {
    event.preventDefault();
    attempt(async () => {
      await api.saveModelKey(key);
      setKey("");
      onSaved();
    });
  };
  return (
    <form onSubmit={save} className="mt-4 flex max-w-[34rem] flex-wrap items-end gap-3">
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
  );
}

/** Says where what was found is from: the pages that were read, the catalogues that hold the book, and the web. */
export function readFrom(found: SuggestedDetails): string {
  const where = [
    found.found.length > 0 ? `in ${found.found.join(" and ")}` : "",
    found.suggestions.some((suggestion) => suggestion.url) ? "on the web" : "",
  ]
    .filter(Boolean)
    .join(" and ");
  if (found.pages > 0) {
    return `Read from ${count(found.pages, "page")} of the book${where && ` and found ${where}`}.`;
  }
  return where ? `Found ${where}.` : "Looked up in the catalogues.";
}

/** What is being done to find the details of a book, and what was done before it, while the search runs. */
export function Doing({ progress }: { progress?: DetailsProgress }) {
  return (
    <>
      <span role="status">{progress?.now ?? "Reading the book"}…</span>
      {progress && progress.steps.length > 0 && <Steps steps={progress.steps} />}
    </>
  );
}

/** What was done to find the details of a book, one step to a line. */
function Steps({ steps }: { steps: string[] }) {
  return (
    <ol aria-label="What was done" className="mt-2 space-y-0.5 text-[0.87rem] text-soft">
      {steps.map((step, index) => (
        <li key={index}>{step}</li>
      ))}
    </ol>
  );
}

/** What was done to find the details of a book, folded away until it is asked for. */
export function Trail({ steps }: { steps: string[] }) {
  if (steps.length === 0) {
    return null;
  }
  return (
    <details className="mt-3 text-[0.87rem] text-soft">
      <summary className="cursor-pointer rounded-sm hover:text-ink">What Claude did</summary>
      <Steps steps={steps} />
    </details>
  );
}

/**
 * The values found for the details of a book, one to a row with where
 * each is from and what it would take the place of. A row is ticked
 * unless its detail is among skipped.
 */
export function SuggestionList({
  suggestions,
  skipped,
  onSkipped,
}: {
  suggestions: Suggestion[];
  skipped: DetailField[];
  onSkipped: (skipped: DetailField[]) => void;
}) {
  return (
    <ul className="mt-3 divide-y divide-rule border-y border-rule">
      {suggestions.map((suggestion) => (
        <li key={suggestion.field}>
          <label className="grid cursor-pointer grid-cols-[1.25rem_6.5rem_minmax(0,1fr)] items-baseline gap-x-3 py-3">
            <input
              type="checkbox"
              className="translate-y-0.5 accent-ink"
              checked={!skipped.includes(suggestion.field)}
              onChange={(event) =>
                onSkipped(
                  event.target.checked
                    ? skipped.filter((field) => field !== suggestion.field)
                    : [...skipped, suggestion.field],
                )
              }
            />
            <span className="text-soft">{fieldNames[suggestion.field]}</span>
            <span className="min-w-0">
              <span className={suggestion.field === "description" ? "line-clamp-4 whitespace-pre-line" : ""}>
                {shownDetail(suggestion.field, suggestion.value)}
              </span>
              <span className="mt-0.5 block text-[0.87rem] text-soft">
                {suggestion.url ? (
                  <a
                    href={suggestion.url}
                    target="_blank"
                    rel="noreferrer"
                    className="rounded-sm underline underline-offset-2 hover:text-ink"
                  >
                    {suggestion.source}
                  </a>
                ) : (
                  suggestion.source
                )}
                {suggestion.replaces && ` · Instead of “${shownDetail(suggestion.field, suggestion.replaces)}”`}
              </span>
            </span>
          </label>
        </li>
      ))}
    </ul>
  );
}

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
  const [found, setFound] = useState<SuggestedDetails>();
  const [skipped, setSkipped] = useState<DetailField[]>([]);

  const search = useDetailsJob(book.id, "details", (details, problem) => {
    if (!details) {
      notify(problem || "The details could not be looked up.", "error");
      setPhase("idle");
      return;
    }
    setFound(details);
    setSkipped([]);
    setPhase(details.suggestions.length > 0 ? "found" : "none");
  });
  const reading = search.running;

  const start = () => {
    if (!outlook.configured) {
      setPhase("key");
      return;
    }
    attempt(async () => search.follow(await api.suggestDetails(book.id)));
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
    return (
      <section aria-label="Suggested details" className="mb-10 max-w-[62ch]">
        <p className="text-soft">{readFrom(found)} Nothing is saved yet.</p>
        <SuggestionList suggestions={found.suggestions} skipped={skipped} onSkipped={setSkipped} />
        <Trail steps={found.steps} />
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
      <div className="text-soft">
        {lead && `${lead} `}
        {reading && <Doing progress={search.progress} />}
        {phase === "none" && (
          <span role="status">
            Nothing was found in the book, the catalogues or on the web.{" "}
          </span>
        )}
        {!reading && (phase === "idle" || phase === "key") && (
          <button
            type="button"
            onClick={start}
            className="rounded-sm text-ink underline underline-offset-4 hover:text-ribbon-deep"
          >
            Suggest details with Claude
          </button>
        )}
        {!reading && phase === "idle" && outlook.configured && ` · about ${dollars((outlook.cost_low + outlook.cost_high) / 2)}`}
        {phase === "none" && found && <Trail steps={found.steps} />}
      </div>
      {phase === "key" && (
        <KeyForm
          onSaved={() => {
            setPhase("idle");
            onKeySaved();
          }}
        />
      )}
    </div>
  );
}
