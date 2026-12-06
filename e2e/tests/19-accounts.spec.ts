import { type Browser, type BrowserContext, expect, type Page, test } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";
import { shelfBook } from "./helpers";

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
