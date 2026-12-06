import { createContext, useContext } from "react";
import type { Session } from "./api";

/** What is assumed until the server has answered: no accounts, as before there were any. */
export const fallbackSession: Session = { accounts: false, setup: false };

/** Carries who is signed in to every page. */
export const SessionContext = createContext<Session>(fallbackSession);

/** Returns whether the server runs with accounts, and who is signed in. */
export function useSession(): Session {
  return useContext(SessionContext);
}

/**
 * Reports whether the person may do what admins do: change the library,
 * use the Kindle, MEGA and the restore, and manage people. Without
 * accounts everybody may. This is the one place the interface decides
 * it; pages ask this and never whether accounts are on.
 */
export function useAdmin(): boolean {
  const session = useSession();
  return !session.accounts || session.user?.role === "admin";
}
