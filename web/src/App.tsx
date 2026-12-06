import { type ReactNode, useEffect } from "react";
import { AccountMenu } from "./AccountMenu";
import { api, type Libraries, type Session, sessionEnded } from "./api";
import { type Loaded, useLoad } from "./hooks";
import { LibrarySwitcher } from "./LibrarySwitcher";
import { NoticesProvider, useNotices } from "./notices";
import { AccountPage } from "./pages/Account";
import { ActivityPage } from "./pages/Activity";
import { ChoosePasswordPage, SetupPage, SignInPage } from "./pages/Auth";
import { BookPage } from "./pages/Book";
import { CategoriesPage } from "./pages/Categories";
import { DevicePage } from "./pages/Device";
import { LibrariesPage } from "./pages/Libraries";
import { LibraryPage } from "./pages/Library";
import { PreviewPage } from "./pages/Preview";
import { RestorePage } from "./pages/Restore";
import { SyncPage } from "./pages/Sync";
import { UsersPage } from "./pages/Users";
import { Link, usePath } from "./router";
import { fallbackSession, SessionContext, useAdmin, useSession } from "./session";
import { fallbackSystem, SystemContext } from "./system";
import { Empty, Problem } from "./ui";

/** The sections of a library. All but the first are for admins. */
const destinations = [
  { to: "/", label: "Library" },
  { to: "/kindle", label: "Kindle" },
  { to: "/sync", label: "MEGA sync" },
  { to: "/activity", label: "Activity" },
];

/** The section where admins manage who can sign in, on a server that runs with accounts. */
const users = { to: "/users", label: "Users" };

/** Reports whether the page at path is for admins: everything that changes the library or the server. */
function adminOnly(path: string): boolean {
  return (
    ["/kindle", "/sync", "/activity", "/categories", "/libraries", "/users"].includes(path) ||
    /^\/books\/\d+\/(edit|restore)$/.test(path)
  );
}

/**
 * Loads the interface afresh on the shelf once someone has signed out,
 * so that nothing of what they had on screen stays behind for the next
 * person at the same computer.
 */
function leave(): void {
  window.location.assign("/");
}

/** Who is signed in and what the frame does about it, as the pages need it. */
interface Account {
  session: Session;
  admin: boolean;
  /** Asks the server again who is signed in. */
  refresh: () => void;
}

/** Reports whether the navigation entry to is the current section. */
function isCurrent(path: string, to: string): boolean {
  return to === "/" ? path === "/" || path === "/categories" || path.startsWith("/books/") : path.startsWith(to);
}

/**
 * Chooses the page for the current path. With no library open there is
 * one page, the libraries; until the server has said which it is, there
 * is none, so that pages do not ask a closed library for their content.
 * A reader who reaches a page for admins is told so.
 */
function page(path: string, libraries: Loaded<Libraries>, account: Account): ReactNode {
  if (account.session.accounts && path === "/account") {
    return <AccountPage onSignedOut={leave} />;
  }
  if (!account.admin && adminOnly(path)) {
    return (
      <Empty title="This page is for admins">
        Your account can browse, read and download books.{" "}
        <Link to="/" className="underline underline-offset-4">
          Go to the library
        </Link>
      </Empty>
    );
  }
  if (account.session.accounts && path === "/users") {
    return <UsersPage onSelfChanged={account.refresh} />;
  }
  if (!libraries.data && !libraries.error) {
    return null;
  }
  if (!account.admin && libraries.data && !libraries.data.current) {
    return <Empty title="No library is open">Choose another library above, or ask an admin.</Empty>;
  }
  if (path === "/libraries" || (libraries.data && !libraries.data.current)) {
    return <LibrariesPage libraries={libraries} />;
  }
  const book = /^\/books\/(\d+)(\/edit)?$/.exec(path);
  if (book) {
    return <BookPage key={book[1]} id={Number(book[1])} editing={book[2] !== undefined} />;
  }
  const preview = /^\/books\/(\d+)\/preview$/.exec(path);
  if (preview) {
    return <PreviewPage key={preview[1]} id={Number(preview[1])} />;
  }
  const restore = /^\/books\/(\d+)\/restore$/.exec(path);
  if (restore) {
    return <RestorePage key={restore[1]} id={Number(restore[1])} />;
  }
  switch (path) {
    case "/":
      return <LibraryPage />;
    case "/categories":
      return <CategoriesPage />;
    case "/kindle":
      return <DevicePage />;
    case "/sync":
      return <SyncPage />;
    case "/activity":
      return <ActivityPage />;
  }
  return (
    <Empty title="There is nothing at this address">
      <Link to="/" className="underline underline-offset-4">
        Go to the library
      </Link>
    </Empty>
  );
}

/** The bar across the top, with the application's name first. */
function TopBar({ children }: { children?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-center gap-x-7 gap-y-2 border-b border-rule bg-paper px-5 py-3 md:sticky md:top-0 md:z-30 md:h-16 md:flex-nowrap md:px-8 md:py-0">
      <Link to="/" className="font-display text-[1.6rem] font-medium tracking-[-0.01em]">
        Athenaeum
      </Link>
      {children}
    </header>
  );
}

/**
 * The frame of the library, for someone who may see it: a bar across
 * the top and the current page under it. The bar holds the
 * application's name, the library that is open, as a control that
 * switches to the others, and the few sections of that library; on a
 * server that runs with accounts, who is signed in comes last. That
 * leaves the side of the window to the page: the shelf uses it to
 * browse by category, and the other pages keep to a width that reads
 * well. With no library open, the sections give way to the page that
 * opens one. A reader has one section, the library.
 */
function Shell({ refresh }: { refresh: () => void }) {
  const path = usePath();
  const session = useSession();
  const admin = useAdmin();
  const { attempt } = useNotices();
  const libraries = useLoad(api.libraries, []);
  const system = useLoad(api.system, []);
  const closed = libraries.data !== undefined && !libraries.data.current;
  const shelf = path === "/" && !closed;
  const sections = admin ? (closed ? [] : destinations).concat(session.accounts ? [users] : []) : destinations.slice(0, 1);
  const signOut = () =>
    attempt(async () => {
      await api.signOutOf();
      leave();
    });
  return (
    <SystemContext.Provider value={system.data ?? fallbackSystem}>
      <div className="flex min-h-screen flex-col">
        <TopBar>
          {libraries.data && (
            <div className="min-w-0 max-w-64 flex-1 md:w-56 md:flex-none">
              <LibrarySwitcher libraries={libraries.data} onRefused={libraries.reload} />
            </div>
          )}
          <nav aria-label="Sections" className="flex basis-full gap-x-6 md:h-full md:basis-auto md:gap-x-7">
            {sections.map(({ to, label }) => {
              const current = isCurrent(path, to);
              return (
                <Link
                  key={to}
                  to={to}
                  aria-current={current ? "page" : undefined}
                  className={
                    "flex items-center border-b-2 py-1 md:-mb-px md:py-0 " +
                    (current ? "border-ribbon font-semibold" : "border-transparent text-soft hover:text-ink")
                  }
                >
                  {label}
                </Link>
              );
            })}
          </nav>
          {session.user && <AccountMenu user={session.user} onSignOut={signOut} />}
        </TopBar>
        <main className={shelf ? "flex-1" : "mx-auto w-full max-w-[72rem] flex-1 px-5 py-7 md:px-10 md:py-9"}>
          {page(path, libraries, { session, admin, refresh })}
        </main>
      </div>
    </SystemContext.Provider>
  );
}

/** The frame of the screens shown before the library: the bar with the name alone, and the screen under it. */
function Door({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-screen flex-col">
      <TopBar />
      <main className="w-full flex-1 px-5 py-7">{children}</main>
    </div>
  );
}

/**
 * The application. It first asks the server who is there. Without
 * accounts that is nobody in particular, and the library shows at once,
 * as it always did. With accounts, a server that has none shows the
 * screen that creates its first admin; a visitor signs in; someone with
 * a temporary password chooses their own; and only then does the
 * library show. When the server says a session has ended, the sign-in
 * screen comes back over the page the person was on, and signing in
 * returns them to it.
 */
export function App() {
  const session = useLoad(api.session, []);
  useEffect(() => {
    window.addEventListener(sessionEnded, session.reload);
    return () => window.removeEventListener(sessionEnded, session.reload);
  }, [session.reload]);
  const state = session.data;
  const entered = (next: Session) => session.set(next);
  let content: ReactNode = null;
  if (state?.accounts && state.setup) {
    content = (
      <Door>
        <SetupPage onDone={entered} />
      </Door>
    );
  } else if (state?.accounts && !state.user) {
    content = (
      <Door>
        <SignInPage onDone={entered} />
      </Door>
    );
  } else if (state?.user?.temporary) {
    content = (
      <Door>
        <ChoosePasswordPage user={state.user} onDone={entered} />
      </Door>
    );
  } else if (state) {
    content = <Shell refresh={session.reload} />;
  } else if (session.error) {
    content = (
      <Door>
        <Problem>The server could not be reached: {session.error}</Problem>
      </Door>
    );
  }
  return (
    <SessionContext.Provider value={state ?? fallbackSession}>
      <NoticesProvider>{content}</NoticesProvider>
    </SessionContext.Provider>
  );
}
