import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { api, type Role, type User } from "../api";
import { Initial } from "../AccountMenu";
import { dateTime, messageOf, sentence } from "../format";
import { useLoad } from "../hooks";
import { useNotices } from "../notices";
import { useSession } from "../session";
import { Button, Confirm, Dialog, Field, PageHeader, Problem, Section } from "../ui";

/** What each role allows, as the form that adds someone says it. */
const roles: { role: Role; label: string; allows: string }[] = [
  { role: "reader", label: "Reader", allows: "Browses, reads in the browser and downloads books." },
  {
    role: "admin",
    label: "Admin",
    allows:
      "Everything a reader can do, plus adding, editing and deleting books, the Kindle, MEGA sync, " +
      "restoring with Claude, and managing users.",
  },
];

/** A temporary password to pass on, and whose it is. */
interface Handover {
  name: string;
  password: string;
  /** Whether the account was just made, or its password reset. */
  fresh: boolean;
}

/** Something an admin is asked to confirm before it happens to an account. */
interface Pending {
  user: User;
  action: "remove" | "reset" | "demote";
}

/** The mark beside a username that says something about the account. */
function Pill({ children }: { children: string }) {
  return <span className="rounded-full border border-rule px-2.5 py-0.5 text-[0.8rem] text-soft">{children}</span>;
}

/**
 * The form that adds someone: a username and a role, each role with
 * what it allows. Reader is chosen to start with.
 */
function AddForm({ onAdded, onCancel }: { onAdded: (handover: Handover) => void; onCancel: () => void }) {
  const [name, setName] = useState("");
  const [role, setRole] = useState<Role>("reader");
  const [error, setError] = useState("");
  const [sending, setSending] = useState(false);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setSending(true);
    try {
      const made = await api.addUser(name, role);
      onAdded({ name: made.user.name, password: made.password, fresh: true });
    } catch (reason) {
      setError(sentence(messageOf(reason)));
      setSending(false);
    }
  };
  return (
    <form onSubmit={submit} className="mt-4">
      <Field
        label="Username"
        value={name}
        onChange={(event) => setName(event.target.value)}
        hint="What they sign in with. It cannot be changed later."
        autoComplete="off"
        autoFocus
        required
      />
      <fieldset className="mt-4">
        <legend className="mb-1 font-medium">Role</legend>
        {roles.map((option) => (
          <label
            key={option.role}
            className={
              "mt-2 flex cursor-pointer items-start gap-3 rounded-sm border px-3.5 py-3 " +
              (role === option.role ? "border-ink shadow-[inset_0_0_0_1px_var(--color-ink)]" : "border-rule")
            }
          >
            <input
              type="radio"
              name="role"
              className="mt-1 accent-ink"
              checked={role === option.role}
              onChange={() => setRole(option.role)}
            />
            <span>
              <span className="font-semibold">{option.label}</span>
              <span className="block text-[0.87rem] text-soft">{option.allows}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {error && (
        <div className="mt-4">
          <Problem>{error}</Problem>
        </div>
      )}
      <div className="mt-6 flex justify-end gap-3">
        <Button onClick={onCancel}>Cancel</Button>
        <Button type="submit" variant="primary" disabled={sending}>
          Create account
        </Button>
      </div>
    </form>
  );
}

/**
 * The temporary password of an account, shown this once for the admin
 * to pass on themselves.
 */
function HandoverNote({ handover, onDone }: { handover: Handover; onDone: () => void }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    await navigator.clipboard.writeText(handover.password);
    setCopied(true);
  };
  return (
    <>
      <p className="mt-2 text-soft">
        Give them this temporary password yourself, in a message or in person. Athenaeum does not send email.
      </p>
      <div className="mt-4 flex gap-2">
        <output
          aria-label="Temporary password"
          className="flex min-h-10 flex-1 items-center rounded-sm border border-rule bg-[#fbfcfa] px-3 font-mono tracking-wide"
        >
          {handover.password}
        </output>
        <Button variant="primary" onClick={copy}>
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      <p className="mt-3 text-[0.87rem] text-soft">
        It is shown only now. It works for one sign-in within 7 days, and {handover.name} then chooses their own
        password.
      </p>
      <div className="mt-6 flex justify-end">
        <Button onClick={onDone}>Done</Button>
      </div>
    </>
  );
}

/**
 * The menu on a person's row: everything an admin can do to the
 * account. What would leave the server without an admin is absent,
 * with a line saying why.
 */
function RowMenu({
  user,
  last,
  onRole,
  onReset,
  onDisable,
  onRemove,
}: {
  user: User;
  last: boolean;
  onRole: () => void;
  onReset: () => void;
  onDisable: () => void;
  onRemove: () => void;
}) {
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
  const item = "block w-full px-3.5 py-2 text-left hover:bg-ink/5 focus:bg-ink/5 focus:outline-none";
  const choose = (action: () => void) => () => {
    setShown(false);
    action();
  };
  return (
    <div
      ref={root}
      className="relative inline-block text-left"
      onKeyDown={(event) => event.key === "Escape" && setShown(false)}
    >
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={shown}
        aria-controls={shown ? menuId : undefined}
        aria-label={`Actions for ${user.name}`}
        className={
          "rounded-sm border px-2.5 py-0.5 font-bold tracking-widest hover:border-ink " +
          (shown ? "border-ink bg-ink/5" : "border-transparent")
        }
        onClick={() => setShown(!shown)}
      >
        ···
      </button>
      {shown && (
        <div
          id={menuId}
          role="menu"
          aria-label={`Actions for ${user.name}`}
          className="absolute right-0 top-full z-40 mt-1 w-64 rounded-sm border border-ink bg-sheet py-1 shadow-[0_6px_0_-3px_rgb(27_33_30/0.18)]"
        >
          {!last && (
            <button type="button" role="menuitem" className={item} onClick={choose(onRole)}>
              {user.role === "admin" ? "Make reader" : "Make admin"}
            </button>
          )}
          <button type="button" role="menuitem" className={item} onClick={choose(onReset)}>
            Reset password…
          </button>
          {!last && (
            <>
              <button
                type="button"
                role="menuitem"
                className={`${item} mt-1 border-t border-rule pt-2.5`}
                onClick={choose(onDisable)}
              >
                {user.disabled ? "Enable account" : "Disable account"}
              </button>
              <button type="button" role="menuitem" className={`${item} text-ribbon-deep`} onClick={choose(onRemove)}>
                Remove…
              </button>
            </>
          )}
          {last && (
            <p className="mt-1 border-t border-rule px-3.5 pb-1.5 pt-2.5 text-[0.87rem] text-soft">
              This is the only admin. Another admin is needed before it can be changed, disabled or removed.
            </p>
          )}
        </div>
      )}
    </div>
  );
}

/** What the dialog that confirms an action says, by action. */
function confirmation(pending: Pending, self: boolean): { title: string; action: string; body: string } {
  const name = pending.user.name;
  switch (pending.action) {
    case "reset":
      return {
        title: `Reset the password of ${name}?`,
        action: "Reset password",
        body: `${name} will be signed out everywhere, and their password stops working. You get a temporary password to give them.`,
      };
    case "demote":
      return {
        title: "Make yourself a reader?",
        action: "Make me a reader",
        body: "You will lose access to this page and to everything else that is for admins. Another admin can undo it.",
      };
    default:
      return {
        title: `Remove ${name}?`,
        action: `Remove ${name}`,
        body: self
          ? "You will be signed out everywhere and will not be able to sign in again. The books are not affected."
          : `${name} will be signed out everywhere and will not be able to sign in again. The books are not affected. To keep the account for later, disable it instead.`,
      };
  }
}

/**
 * The page where admins manage who can sign in: add someone, change a
 * role, reset a password, disable or remove an account. onSelfChanged
 * is called when the admin changed their own account, so that the
 * interface asks again who they are.
 */
export function UsersPage({ onSelfChanged }: { onSelfChanged: () => void }) {
  const session = useSession();
  const { notify, attempt } = useNotices();
  const users = useLoad(api.users, []);
  const [adding, setAdding] = useState(false);
  const [handover, setHandover] = useState<Handover>();
  const [pending, setPending] = useState<Pending>();
  const me = session.user?.name;
  const admins = users.data?.filter((user) => user.role === "admin" && !user.disabled).length ?? 0;

  const changed = (list: User[], name: string) => {
    users.set(list);
    if (name === me) {
      onSelfChanged();
    }
  };
  const setRole = (user: User, role: Role) =>
    attempt(async () => {
      changed(await api.changeUser(user.name, { role }), user.name);
      notify(`${user.name} is now ${role === "admin" ? "an admin" : "a reader"}`);
    });
  const setDisabled = (user: User, disabled: boolean) =>
    attempt(async () => {
      changed(await api.changeUser(user.name, { disabled }), user.name);
      notify(disabled ? `${user.name} can no longer sign in` : `${user.name} can sign in again`);
    });
  const confirm = () => {
    const asked = pending;
    setPending(undefined);
    if (!asked) {
      return;
    }
    attempt(async () => {
      switch (asked.action) {
        case "reset": {
          const { password } = await api.resetUser(asked.user.name);
          users.reload();
          setHandover({ name: asked.user.name, password, fresh: false });
          return;
        }
        case "demote":
          return setRole(asked.user, "reader");
        default:
          changed(await api.removeUser(asked.user.name), asked.user.name);
          notify(`Removed ${asked.user.name}`);
      }
    });
  };
  const words = pending && confirmation(pending, pending.user.name === me);

  return (
    <>
      <PageHeader
        title="Users"
        lead="People who can sign in to this server. Admins manage the books and the users; readers browse, read and download."
      >
        <Button variant="primary" onClick={() => setAdding(true)}>
          Add someone
        </Button>
      </PageHeader>
      {users.error && <Problem>The users could not be loaded: {users.error}</Problem>}
      {users.data && (
        <Section title="People">
          <table className="w-full border-collapse">
            <thead>
              <tr className="border-b border-rule text-left text-[0.87rem] text-soft">
                <th className="w-[45%] py-2 pr-3 font-medium">Username</th>
                <th className="w-[18%] py-2 pr-3 font-medium">Role</th>
                <th className="py-2 pr-3 font-medium">Last seen</th>
                <th className="py-2">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {users.data.map((user) => (
                <tr key={user.name} className="border-b border-rule">
                  <td className="py-3 pr-3">
                    <span className="flex flex-wrap items-center gap-2.5">
                      <Initial name={user.name} />
                      <span className="font-semibold">{user.name}</span>
                      {user.name === me && <Pill>you</Pill>}
                      {user.disabled && <Pill>disabled</Pill>}
                      {user.temporary && <Pill>temporary password</Pill>}
                    </span>
                  </td>
                  <td className="py-3 pr-3">{user.role === "admin" ? "Admin" : "Reader"}</td>
                  <td className="py-3 pr-3 text-soft">
                    {user.name === me ? "Now" : user.last_seen ? dateTime(user.last_seen) : "Never"}
                  </td>
                  <td className="py-3 text-right">
                    <RowMenu
                      user={user}
                      last={user.role === "admin" && !user.disabled && admins === 1}
                      onRole={() =>
                        user.name === me && user.role === "admin"
                          ? setPending({ user, action: "demote" })
                          : setRole(user, user.role === "admin" ? "reader" : "admin")
                      }
                      onReset={() => setPending({ user, action: "reset" })}
                      onDisable={() => setDisabled(user, !user.disabled)}
                      onRemove={() => setPending({ user, action: "remove" })}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Section>
      )}
      <Dialog open={adding} title="Add someone" onClose={() => setAdding(false)}>
        <AddForm
          onCancel={() => setAdding(false)}
          onAdded={(made) => {
            setAdding(false);
            setHandover(made);
            users.reload();
          }}
        />
      </Dialog>
      <Dialog
        open={handover !== undefined}
        title={handover?.fresh ? `${handover.name} can now sign in` : `A new password for ${handover?.name}`}
        onClose={() => setHandover(undefined)}
      >
        {handover && <HandoverNote handover={handover} onDone={() => setHandover(undefined)} />}
      </Dialog>
      <Confirm
        open={pending !== undefined}
        title={words?.title ?? ""}
        action={words?.action ?? ""}
        onCancel={() => setPending(undefined)}
        onConfirm={confirm}
      >
        {words?.body}
      </Confirm>
    </>
  );
}
