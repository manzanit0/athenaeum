import { type FormEvent, type ReactNode, useState } from "react";
import { api, type Session, type User } from "../api";
import { messageOf, sentence } from "../format";
import { Button, Field, Problem } from "../ui";

/** The shortest password the server accepts. */
export const minPassword = 15;

/** The card the screens shown before the library sit in. */
function Card({ title, lead, children }: { title: string; lead?: ReactNode; children: ReactNode }) {
  return (
    <div className="mx-auto mt-6 w-full max-w-[27rem] rounded-sm border border-rule bg-sheet px-8 py-8 md:mt-14">
      <h1 className="font-display text-[1.7rem] font-medium leading-tight tracking-[-0.01em]">{title}</h1>
      {lead && <p className="mt-1.5 text-soft">{lead}</p>}
      {children}
    </div>
  );
}

/**
 * A form that sends what was typed and reports why it was refused. The
 * button is off while the request is on its way.
 */
function useSubmit(send: () => Promise<Session>, onDone: (session: Session) => void) {
  const [error, setError] = useState("");
  const [sending, setSending] = useState(false);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setSending(true);
    try {
      onDone(await send());
    } catch (reason) {
      setError(sentence(messageOf(reason)));
      setSending(false);
    }
  };
  return { error, sending, submit };
}

/**
 * The first screen of a server that runs with accounts and has none:
 * whoever fills it in becomes its first admin.
 */
export function SetupPage({ onDone }: { onDone: (session: Session) => void }) {
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const { error, sending, submit } = useSubmit(() => api.setUp(name, password), onDone);
  return (
    <Card
      title="Set up Athenaeum"
      lead="This server runs with accounts and has none yet. The account you create now is its first admin."
    >
      <form onSubmit={submit} className="mt-5 flex flex-col gap-4">
        <Field label="Username" value={name} onChange={(event) => setName(event.target.value)} autoComplete="username" autoFocus required />
        <Field
          label="Password"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          hint={`At least ${minPassword} characters.`}
          autoComplete="new-password"
          minLength={minPassword}
          required
        />
        {error && <Problem>{error}</Problem>}
        <Button type="submit" variant="primary" className="mt-2 w-full" disabled={sending}>
          Create admin account
        </Button>
      </form>
    </Card>
  );
}

/** The sign-in screen. There is no sign-up and no way to ask for a password by email: an admin does both. */
export function SignInPage({ onDone }: { onDone: (session: Session) => void }) {
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const { error, sending, submit } = useSubmit(() => api.signInAs(name, password), onDone);
  return (
    <Card title="Sign in">
      <form onSubmit={submit} className="mt-5 flex flex-col gap-4">
        <Field label="Username" value={name} onChange={(event) => setName(event.target.value)} autoComplete="username" autoFocus required />
        <Field
          label="Password"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          autoComplete="current-password"
          required
        />
        {error && <Problem>{error}</Problem>}
        <Button type="submit" variant="primary" className="mt-2 w-full" disabled={sending}>
          Sign in
        </Button>
      </form>
      <p className="mt-5 text-[0.87rem] text-soft">No account, or forgotten your password? Ask an admin of this library.</p>
    </Card>
  );
}

/**
 * The only screen a temporary password opens: the person chooses their
 * own before they see anything else.
 */
export function ChoosePasswordPage({ user, onDone }: { user: User; onDone: (session: Session) => void }) {
  const [password, setPassword] = useState("");
  const { error, sending, submit } = useSubmit(() => api.changePassword("", password), onDone);
  return (
    <Card
      title="Choose your password"
      lead={`Welcome, ${user.name}. The password you signed in with was temporary. Choose your own to continue.`}
    >
      <form onSubmit={submit} className="mt-5 flex flex-col gap-4">
        <Field
          label="New password"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          hint={`At least ${minPassword} characters.`}
          autoComplete="new-password"
          minLength={minPassword}
          autoFocus
          required
        />
        {error && <Problem>{error}</Problem>}
        <Button type="submit" variant="primary" className="mt-2 w-full" disabled={sending}>
          Save and go to the library
        </Button>
      </form>
    </Card>
  );
}
