import { type Browser, type BrowserContext, expect, type Page, test } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";
import { notice, shelfBook } from "./helpers";

/** The server that runs with accounts, started beside the other one. */
const origin = `http://localhost:${process.env.ATHENAEUM_E2E_ACCOUNTS_PORT ?? "8092"}`;

/** A sample file generated for the server that runs with accounts. */
const piranesi = path.join(__dirname, "..", ".work-accounts", "fixtures", "piranesi.epub");

const admin = { name: "javier", password: "a password long enough" };
const reader = { name: "ines", password: "another long password" };

/** Opens a browser of its own on the server that runs with accounts. */
async function visit(browser: Browser): Promise<{ context: BrowserContext; page: Page }> {
  const context = await browser.newContext({ baseURL: origin });
  return { context, page: await context.newPage() };
}

/** Signs in on the sign-in screen. */
async function signIn(page: Page, who: { name: string; password: string }): Promise<void> {
  await page.getByLabel("Username").fill(who.name);
  await page.getByLabel("Password").fill(who.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test.describe.configure({ mode: "serial" });

let temporary = "";

test("the first visitor sets the server up and becomes its admin", async ({ browser }) => {
  const { context, page } = await visit(browser);
  await page.goto("/sync");
  await expect(page.getByRole("heading", { name: "Set up Athenaeum" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Sections" })).toHaveCount(0);
  await page.getByLabel("Username").fill(admin.name);
  await page.getByLabel("Password").fill(admin.password);
  await page.getByRole("button", { name: "Create admin account" }).click();

  // The page that was asked for shows, with today's sections plus Users.
  await expect(page.getByRole("heading", { name: "MEGA sync" })).toBeVisible();
  const sections = page.getByRole("navigation", { name: "Sections" });
  await expect(sections.getByRole("link")).toHaveText(["Library", "Kindle", "MEGA sync", "Activity", "Users"]);
  await expect(page.getByRole("button", { name: "Account: javier" })).toBeVisible();

  const added = await context.request.post("/api/books", { multipart: { files: fs.createReadStream(piranesi) } });
  expect(added.status()).toBe(201);
  await context.close();
});

test("an admin adds a reader and gets a temporary password to pass on", async ({ browser }) => {
  const { context, page } = await visit(browser);
  await page.goto("/users");
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await signIn(page, { name: admin.name, password: "not the password at all" });
  await expect(page.getByRole("alert")).toHaveText("That username and password do not match.");
  await signIn(page, admin);

  await expect(page.getByRole("heading", { name: "Users" })).toBeVisible();
  await page.getByRole("button", { name: "Add someone" }).click();
  await page.getByLabel("Username").fill(reader.name);
  await expect(page.getByRole("radio", { name: /Reader/ })).toBeChecked();
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByRole("heading", { name: "ines can now sign in" })).toBeVisible();
  temporary = (await page.getByLabel("Temporary password").textContent()) ?? "";
  expect(temporary).toMatch(/^[a-z2-7]{4}(-[a-z2-7]{4}){3}$/);
  await page.getByRole("button", { name: "Done" }).click();

  const row = page.getByRole("row", { name: /ines/ });
  await expect(row).toContainText("temporary password");
  await expect(row).toContainText("Never");

  // The only admin cannot be demoted, disabled or removed.
  await page.getByRole("button", { name: "Actions for javier" }).click();
  const menu = page.getByRole("menu", { name: "Actions for javier" });
  await expect(menu.getByRole("menuitem")).toHaveText(["Reset password…"]);
  await expect(menu).toContainText("This is the only admin");
  await context.close();
});

test("a reader chooses a password, then finds, reads and downloads a book", async ({ browser }) => {
  const { context, page } = await visit(browser);
  await page.goto("/");
  await signIn(page, { name: reader.name, password: temporary });

  // A temporary password opens one screen only.
  await expect(page.getByRole("heading", { name: "Choose your password" })).toBeVisible();
  expect((await context.request.get("/api/books")).status()).toBe(403);
  await page.getByLabel("New password").fill(reader.password);
  await page.getByRole("button", { name: "Save and go to the library" }).click();

  // The shelf, with nothing on it a reader cannot use.
  await expect(shelfBook(page, "Piranesi", "Susanna Clarke")).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Sections" }).getByRole("link")).toHaveText(["Library"]);
  await expect(page.getByText("Add books")).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "Select Piranesi" })).toHaveCount(0);
  await page.getByRole("button", { name: /Default library/ }).click();
  await expect(page.getByRole("menu", { name: "Libraries" }).getByRole("menuitem")).toHaveCount(0);
  await page.keyboard.press("Escape");

  // The book: its main action is the download.
  await shelfBook(page, "Piranesi", "Susanna Clarke").click();
  await expect(page.getByRole("heading", { name: "Piranesi" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Edit book" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Send to Kindle" })).toHaveCount(0);
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download EPUB", exact: true }).first().click();
  expect((await download).suggestedFilename()).toMatch(/\.epub$/);
  await page.getByRole("link", { name: "Read in the browser" }).click();
  await expect(page).toHaveURL(/\/books\/\d+\/preview$/);

  // What is for admins says so, and the server refuses it whatever the page shows.
  await page.goto("/sync");
  await expect(page.getByText("This page is for admins")).toBeVisible();
  expect((await context.request.get("/api/sync")).status()).toBe(403);
  expect((await context.request.delete("/api/books/1")).status()).toBe(403);

  // Their own account.
  await page.getByRole("button", { name: "Account: ines" }).click();
  await page.getByRole("menuitem", { name: "Account" }).click();
  await expect(page.getByText("a reader of this library")).toBeVisible();
  await context.storageState({ path: path.join(__dirname, "..", ".work-accounts", "ines.json") });
  await context.close();
});

test("disabling an account signs the person out until it is enabled again", async ({ browser }) => {
  const mine = await visit(browser);
  await mine.page.goto("/users");
  await signIn(mine.page, admin);
  const theirs = await browser.newContext({
    baseURL: origin,
    storageState: path.join(__dirname, "..", ".work-accounts", "ines.json"),
  });
  const page = await theirs.newPage();
  await page.goto("/");
  await expect(shelfBook(page, "Piranesi", "Susanna Clarke")).toBeVisible();

  await mine.page.getByRole("button", { name: "Actions for ines" }).click();
  await mine.page.getByRole("menuitem", { name: "Disable account" }).click();
  await expect(mine.page.getByRole("row", { name: /ines/ })).toContainText("disabled");

  // Their next action shows the sign-in screen, and signing in is refused.
  await shelfBook(page, "Piranesi", "Susanna Clarke").click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await signIn(page, reader);
  await expect(page.getByRole("alert")).toHaveText("That username and password do not match.");

  await mine.page.getByRole("button", { name: "Actions for ines" }).click();
  await mine.page.getByRole("menuitem", { name: "Enable account" }).click();
  await signIn(page, reader);
  // Signing in returns them to the page they were on.
  await expect(page.getByRole("heading", { name: "Piranesi" })).toBeVisible();

  // Removing asks first.
  await mine.page.getByRole("button", { name: "Actions for ines" }).click();
  await mine.page.getByRole("menuitem", { name: "Remove…" }).click();
  await mine.page.getByRole("button", { name: "Remove ines" }).click();
  await expect(mine.page.getByRole("row", { name: /ines/ })).toHaveCount(0);

  // Signing out shows the sign-in screen.
  await mine.page.getByRole("button", { name: "Account: javier" }).click();
  await mine.page.getByRole("menuitem", { name: "Sign out" }).click();
  await expect(mine.page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await theirs.close();
  await mine.context.close();
});

const second = { name: "marta", password: "the password marta chose" };
const other = { name: "tomas", password: "what tomas signs in with", changed: "what tomas changed it to" };

/** The folder the second library of these tests is made in. */
const novels = path.join(__dirname, "..", ".work-accounts", "shelves", "Novels");

/** Opens the menu on a person's row of the Users page and chooses from it. */
async function act(page: Page, name: string, action: string): Promise<void> {
  await page.getByRole("button", { name: `Actions for ${name}` }).click();
  await page.getByRole("menuitem", { name: action }).click();
}

/** Reads the temporary password the Users page shows, and closes the dialog. */
async function handedOver(page: Page): Promise<string> {
  const password = (await page.getByLabel("Temporary password").textContent()) ?? "";
  await page.getByRole("button", { name: "Done" }).click();
  return password;
}

/** Signs in with a temporary password and chooses one's own. */
async function join(page: Page, who: { name: string; password: string }, issued: string): Promise<void> {
  await signIn(page, { name: who.name, password: issued });
  await expect(page.getByRole("heading", { name: "Choose your password" })).toBeVisible();
  await page.getByLabel("New password").fill(who.password);
  await page.getByRole("button", { name: "Save and go to the library" }).click();
  await expect(page.getByRole("heading", { name: "Choose your password" })).toHaveCount(0);
}

test("an admin adds a second admin, who cannot keep the temporary password", async ({ browser }) => {
  const mine = await visit(browser);
  await mine.page.goto("/users");
  await signIn(mine.page, admin);
  await mine.page.getByRole("button", { name: "Add someone" }).click();
  await mine.page.getByLabel("Username").fill(second.name);
  await mine.page.getByRole("radio", { name: /Admin/ }).check();
  await mine.page.getByRole("button", { name: "Create account" }).click();
  await expect(mine.page.getByRole("heading", { name: "marta can now sign in" })).toBeVisible();
  const issued = await handedOver(mine.page);
  await expect(mine.page.getByRole("row", { name: /marta/ })).toContainText("Admin");

  // A username is one person's.
  await mine.page.getByRole("button", { name: "Add someone" }).click();
  await mine.page.getByLabel("Username").fill(second.name);
  await mine.page.getByRole("button", { name: "Create account" }).click();
  await expect(mine.page.getByRole("alert")).toHaveText("That username is taken.");
  await mine.page.getByRole("button", { name: "Cancel" }).click();

  // With a second admin, the first can be changed like anyone else.
  await mine.page.getByRole("button", { name: "Actions for javier" }).click();
  const menu = mine.page.getByRole("menu", { name: "Actions for javier" });
  await expect(menu.getByRole("menuitem")).toHaveText(["Make reader", "Reset password…", "Disable account", "Remove…"]);
  await mine.page.keyboard.press("Escape");

  const theirs = await visit(browser);
  await theirs.page.goto("/users");
  await signIn(theirs.page, { name: second.name, password: issued });
  await theirs.page.getByLabel("New password").fill(issued);
  await theirs.page.getByRole("button", { name: "Save and go to the library" }).click();
  await expect(theirs.page.getByRole("alert")).toHaveText("The new password must differ from the current one.");
  await theirs.page.getByLabel("New password").fill(second.password);
  await theirs.page.getByRole("button", { name: "Save and go to the library" }).click();

  // The page they asked for, which is for admins.
  await expect(theirs.page.getByRole("heading", { name: "Users" })).toBeVisible();
  await expect(theirs.page.getByRole("row", { name: /marta/ })).toContainText("you");
  await theirs.context.close();
  await mine.context.close();
});

test("an admin changes a role and resets a password", async ({ browser }) => {
  const mine = await visit(browser);
  await mine.page.goto("/users");
  await signIn(mine.page, admin);
  await mine.page.getByRole("button", { name: "Add someone" }).click();
  await mine.page.getByLabel("Username").fill(other.name);
  await mine.page.getByRole("button", { name: "Create account" }).click();
  const issued = await handedOver(mine.page);

  const theirs = await visit(browser);
  const page = theirs.page;
  await page.goto("/");
  await join(page, other, issued);
  const sections = page.getByRole("navigation", { name: "Sections" }).getByRole("link");
  await expect(sections).toHaveText(["Library"]);
  await expect(mine.page.getByRole("row", { name: /tomas/ })).toContainText("temporary password");
  await mine.page.reload();
  await expect(mine.page.getByRole("row", { name: /tomas/ })).not.toContainText("temporary password");

  // A role takes effect without the person signing in again.
  await act(mine.page, other.name, "Make admin");
  await expect(notice(mine.page, "tomas is now an admin")).toBeVisible();
  await page.reload();
  await expect(sections).toHaveText(["Library", "Kindle", "MEGA sync", "Activity", "Users"]);
  await act(mine.page, other.name, "Make reader");
  await expect(notice(mine.page, "tomas is now a reader")).toBeVisible();
  await page.reload();
  await expect(sections).toHaveText(["Library"]);

  // A reset asks first, signs the person out and makes the old password useless.
  await act(mine.page, other.name, "Reset password…");
  await expect(mine.page.getByRole("heading", { name: "Reset the password of tomas?" })).toBeVisible();
  await mine.page.getByRole("button", { name: "Reset password", exact: true }).click();
  await expect(mine.page.getByRole("heading", { name: "A new password for tomas" })).toBeVisible();
  const reset = await handedOver(mine.page);
  await expect(mine.page.getByRole("row", { name: /tomas/ })).toContainText("temporary password");

  await page.reload();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await signIn(page, other);
  await expect(page.getByRole("alert")).toHaveText("That username and password do not match.");
  await join(page, other, reset);
  await expect(shelfBook(page, "Piranesi", "Susanna Clarke")).toBeVisible();
  await theirs.context.close();
  await mine.context.close();
});

test("someone changes their own password and signs out everywhere", async ({ browser }) => {
  const here = await visit(browser);
  const there = await visit(browser);
  await here.page.goto("/account");
  await signIn(here.page, other);
  await there.page.goto("/");
  await signIn(there.page, other);
  await expect(shelfBook(there.page, "Piranesi", "Susanna Clarke")).toBeVisible();

  const page = here.page;
  await expect(page.getByRole("heading", { name: "Account" })).toBeVisible();
  await page.getByLabel("Current password").fill("not what it is");
  await page.getByLabel("New password").fill(other.changed);
  await page.getByRole("button", { name: "Change password" }).click();
  await expect(page.getByText(/current password is not right/i)).toBeVisible();

  await page.getByLabel("Current password").fill(other.password);
  await page.getByLabel("New password").fill(other.changed);
  await page.getByRole("button", { name: "Change password" }).click();
  await expect(notice(page, "Password changed. Your other devices were signed out.")).toBeVisible();

  // This device stays signed in; the other one does not.
  await page.reload();
  await expect(page.getByRole("heading", { name: "Account" })).toBeVisible();
  await there.page.reload();
  await expect(there.page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await signIn(there.page, { name: other.name, password: other.changed });
  await expect(shelfBook(there.page, "Piranesi", "Susanna Clarke")).toBeVisible();

  await page.getByRole("button", { name: "Sign out everywhere" }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await there.page.reload();
  await expect(there.page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await there.context.close();
  await here.context.close();
});

test("each person switches library for themselves", async ({ browser }) => {
  fs.rmSync(path.dirname(novels), { recursive: true, force: true });
  fs.mkdirSync(path.dirname(novels), { recursive: true });
  const mine = await visit(browser);
  const theirs = await visit(browser);
  await mine.page.goto("/libraries");
  await signIn(mine.page, admin);
  await theirs.page.goto("/");
  await signIn(theirs.page, { name: other.name, password: other.changed });

  // An admin starts a library and is taken to it; nobody else is.
  await mine.page.getByLabel("Folder").fill(novels);
  await mine.page.getByRole("button", { name: "Create folder and start a library" }).click();
  await expect(mine.page.getByRole("button", { name: "Library: Novels", exact: true })).toBeVisible();
  await expect(shelfBook(mine.page, "Piranesi", "Susanna Clarke")).toHaveCount(0);
  await theirs.page.reload();
  await expect(shelfBook(theirs.page, "Piranesi", "Susanna Clarke")).toBeVisible();

  // A reader is offered every library, and nothing to manage them with.
  await theirs.page.getByRole("button", { name: "Library: Default library", exact: true }).click();
  const menu = theirs.page.getByRole("menu", { name: "Libraries" });
  await expect(menu.getByRole("menuitemradio")).toHaveCount(2);
  await expect(menu.getByRole("menuitem")).toHaveCount(0);
  await menu.getByRole("menuitemradio", { name: "Novels" }).click();
  await expect(theirs.page.getByRole("button", { name: "Library: Novels", exact: true })).toBeVisible();
  await expect(shelfBook(theirs.page, "Piranesi", "Susanna Clarke")).toHaveCount(0);

  // The admin goes back; the reader stays where they were.
  await mine.page.getByRole("button", { name: "Library: Novels", exact: true }).click();
  await mine.page.getByRole("menu", { name: "Libraries" }).getByRole("menuitemradio", { name: "Default library" }).click();
  await expect(shelfBook(mine.page, "Piranesi", "Susanna Clarke")).toBeVisible();
  await theirs.page.reload();
  await expect(theirs.page.getByRole("button", { name: "Library: Novels", exact: true })).toBeVisible();
  expect((await theirs.context.request.post("/api/libraries", { data: { path: path.join(novels, "Other") } })).status()).toBe(403);

  await theirs.page.getByRole("button", { name: "Library: Novels", exact: true }).click();
  await menu.getByRole("menuitemradio", { name: "Default library" }).click();
  await expect(shelfBook(theirs.page, "Piranesi", "Susanna Clarke")).toBeVisible();
  await theirs.context.close();
  await mine.context.close();
});

test("the activity log says who started each piece of work", async ({ browser }) => {
  const { context, page } = await visit(browser);
  await page.goto("/");
  await signIn(page, admin);
  await shelfBook(page, "Piranesi", "Susanna Clarke").click();
  await page.getByRole("link", { name: "Edit book" }).click();
  await page.getByLabel("Convert to").selectOption("mobi");
  await page.getByRole("button", { name: "Convert", exact: true }).click();
  await expect(notice(page, "Converted to MOBI")).toBeVisible();

  await page.goto("/activity");
  const entry = page.getByRole("listitem").filter({ hasText: 'Convert "Piranesi" from EPUB to MOBI' }).first();
  await expect(entry).toContainText("Done");
  await expect(entry).toContainText("javier");
  await context.close();
});
