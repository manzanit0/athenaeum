import { type FormEvent, useState } from "react";
import { api } from "../api";
import { useNotices } from "../notices";
import { useSession } from "../session";
import { Button, Field, PageHeader, Section } from "../ui";
import { minPassword } from "./Auth";

/**
 * The page where anyone signed in looks after their own account:
 * change the password, and sign out here or everywhere. onSignedOut is
 * called once nobody is signed in on this device any more.
 */
export function AccountPage({ onSignedOut }: { onSignedOut: () => void }) {
  const { user } = useSession();
  const { notify, attempt } = useNotices();
  const [current, setCurrent] = useState("");
  const [password, setPassword] = useState("");
  const [saving, setSaving] = useState(false);
  if (!user) {
    return null;
  }
  const change = async (event: FormEvent) => {
    event.preventDefault();
    setSaving(true);
    await attempt(async () => {
      await api.changePassword(current, password);
      setCurrent("");
      setPassword("");
      notify("Password changed. Your other devices were signed out.");
    });
    setSaving(false);
  };
  const leave = (everywhere: boolean) =>
    attempt(async () => {
      await (everywhere ? api.signOutEverywhere() : api.signOutOf());
      onSignedOut();
    });
  return (
    <>
      <PageHeader
        title="Account"
        lead={
          <>
            Signed in as <strong className="font-semibold text-ink">{user.name}</strong>,{" "}
            {user.role === "admin" ? "an admin" : "a reader"} of this library.
          </>
        }
      >
        <Button onClick={() => leave(false)}>Sign out</Button>
      </PageHeader>
      <div className="max-w-[26rem]">
        <Section title="Password">
          <form onSubmit={change} className="flex flex-col gap-4">
            <Field
              label="Current password"
              type="password"
              value={current}
              onChange={(event) => setCurrent(event.target.value)}
              autoComplete="current-password"
              required
            />
            <Field
              label="New password"
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              hint={`At least ${minPassword} characters.`}
              autoComplete="new-password"
              minLength={minPassword}
              required
            />
            <Button type="submit" variant="primary" className="self-start" disabled={saving}>
              Change password
            </Button>
          </form>
        </Section>
        <Section title="Signed-in devices">
          <p className="text-soft">
            Changing your password signs you out everywhere else. You can also sign out everywhere, this device included,
            without changing it.
          </p>
          <Button className="mt-4" onClick={() => leave(true)}>
            Sign out everywhere
          </Button>
        </Section>
      </div>
    </>
  );
}
