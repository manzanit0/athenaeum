import { type KeyboardEvent, useEffect, useId, useRef, useState } from "react";
import type { User } from "./api";
import { Link } from "./router";

/** The first letter of a username in a disc, standing in for a picture. */
export function Initial({ name }: { name: string }) {
  return (
    <span
      aria-hidden
      className="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-ink text-[0.75rem] font-semibold uppercase text-sheet"
    >
      {name.slice(0, 1)}
    </span>
  );
}

/**
 * The control at the end of the top bar that says who is signed in. It
 * opens a menu with their role, the way to their account, and sign out.
 */
export function AccountMenu({ user, onSignOut }: { user: User; onSignOut: () => void }) {
  const menuId = useId();
  const root = useRef<HTMLDivElement>(null);
  const [shown, setShown] = useState(false);
  useEffect(() => {
    if (!shown) {
      return;
    }
    const away = (event: PointerEvent) => {
      if (!root.current?.contains(event.target as Node)) {
        setShown(false);
      }
    };
    document.addEventListener("pointerdown", away);
    root.current?.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
    return () => document.removeEventListener("pointerdown", away);
  }, [shown]);
  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape" && shown) {
      setShown(false);
      root.current?.querySelector<HTMLElement>("[aria-haspopup]")?.focus();
    }
  };
  const item = "block w-full px-3.5 py-2 text-left hover:bg-ink/5 focus:bg-ink/5 focus:outline-none";
  return (
    <div ref={root} className="relative ml-auto" onKeyDown={keys}>
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={shown}
        aria-controls={shown ? menuId : undefined}
        aria-label={`Account: ${user.name}`}
        className={
          "flex items-center gap-2 rounded-sm border bg-sheet px-3 py-2 font-medium hover:border-ink " +
          (shown ? "border-ink" : "border-rule")
        }
        onClick={() => setShown(!shown)}
      >
        <Initial name={user.name} />
        <span className="max-w-32 truncate">{user.name}</span>
        <svg aria-hidden viewBox="0 0 10 6" className="h-1.5 w-2.5 text-soft" fill="none" stroke="currentColor">
          <path d="M1 1l4 4 4-4" strokeWidth="1.5" />
        </svg>
      </button>
      {shown && (
        <div
          id={menuId}
          role="menu"
          aria-label="Account"
          className="absolute right-0 top-full z-40 mt-1 w-56 rounded-sm border border-ink bg-sheet py-1 shadow-[0_6px_0_-3px_rgb(27_33_30/0.18)]"
        >
          <p className="border-b border-rule px-3.5 pb-2.5 pt-1.5">
            <span className="block truncate font-semibold">{user.name}</span>
            <span className="text-[0.87rem] text-soft">{user.role === "admin" ? "Admin" : "Reader"}</span>
          </p>
          <Link to="/account" role="menuitem" className={`${item} mt-1`} onClick={() => setShown(false)}>
            Account
          </Link>
          <button
            type="button"
            role="menuitem"
            className={item}
            onClick={() => {
              setShown(false);
              onSignOut();
            }}
          >
            Sign out
          </button>
        </div>
      )}
    </div>
  );
}
