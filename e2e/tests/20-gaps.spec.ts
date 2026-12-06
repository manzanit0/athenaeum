import { expect, test } from "@playwright/test";
import { addBook, notice } from "./helpers";

test("offers a cover where the book has none, and takes the change back", async ({ page, request }) => {
  const book = await addBook(request, "lead-line.pdf");
  await page.goto(`/books/${book.id}`);
  await page.getByRole("button", { name: "Find a cover" }).click();

  // The few closest covers, the first already chosen, and nothing else to decide.
  const dialog = page.getByRole("dialog", { name: "A cover for “The Lead Line”" });
  await expect(dialog.getByRole("radio")).toHaveCount(3);
  await expect(dialog.getByRole("radio", { name: "Open Library · 200×300" })).toBeChecked();
  await expect(dialog.getByLabel("Title")).toHaveCount(0);

  // Searching differently and uploading wait behind one link.
  await dialog.getByRole("button", { name: "None of these?" }).click();
  await expect(dialog.getByLabel("Title")).toHaveValue("The Lead Line");
  await expect(dialog.getByText("Upload an image instead")).toBeVisible();

  await dialog.getByRole("button", { name: "Use this cover" }).click();
  await expect(dialog).toBeHidden();
  expect((await request.get(`/api/books/${book.id}/cover`)).status()).toBe(200);

  await notice(page, "Cover changed").getByRole("button", { name: "Undo" }).click();
  await expect(notice(page, "Cover removed")).toBeVisible();
  expect((await request.get(`/api/books/${book.id}/cover`)).status()).toBe(404);
  await expect(page.getByRole("button", { name: "Find a cover" })).toBeVisible();
});

test("suggests the details of a book that has none, and saves the ones that are kept", async ({ page, request }) => {
  await request.put("/api/restore/key", { data: { key: "sk-ant-test" } });
  const book = await addBook(request, "lead-line.pdf");
  await page.goto(`/books/${book.id}`);
  await expect(page.getByText("Nothing has been written down about this book yet.")).toBeVisible();
  await page.getByRole("button", { name: "Suggest details with Claude" }).click();

  // What was found, each with where it is from, all kept unless unticked.
  const found = page.getByRole("region", { name: "Suggested details" });
  await expect(found.getByText("Read from 1 page of the book and found in Open Library. Nothing is saved yet.")).toBeVisible();
  await expect(found.getByRole("checkbox")).toHaveCount(6);
  await expect(found.getByRole("listitem").filter({ hasText: "Publisher" })).toContainText("Pendeen Press");
  // Categories are Claude's own choice, and say which of them the library does not have yet.
  await expect(found.getByRole("listitem").filter({ hasText: "Categories" })).toContainText("Chosen by Claude · new:");
  await expect(found.getByRole("listitem").filter({ hasText: "Categories" })).toContainText("Voyages / Surveying");
  await expect(found.getByRole("listitem").filter({ hasText: "Copyright page, page 1" })).toContainText("9780306406157");
  await found.getByRole("checkbox", { name: /Language/ }).uncheck();
  await found.getByRole("button", { name: "Save 5 details" }).click();

  await expect(found).toHaveCount(0);
  await expect(page.getByText("Pendeen Press")).toBeVisible();
  await expect(page.getByRole("link", { name: /Surveying/ })).toBeVisible();
  await expect(page.getByText("English")).toHaveCount(0);
  // A book with details is not asked about again.
  await expect(page.getByRole("button", { name: "Suggest details with Claude" })).toHaveCount(0);

  await notice(page, "Saved 5 details").getByRole("button", { name: "Undo" }).click();
  await expect(notice(page, "The details are as they were")).toBeVisible();
  await expect(page.getByText("Pendeen Press")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Suggest details with Claude" })).toBeVisible();
});

test("searches the web for a book the catalogues do not hold, and says what it is doing", async ({ page, request }) => {
  await request.put("/api/restore/key", { data: { key: "sk-ant-test" } });
  const book = await addBook(request, "lead-line.pdf");
  await request.patch(`/api/books/${book.id}`, { data: { title: "Nothing" } });
  await page.goto(`/books/${book.id}`);
  await page.getByRole("button", { name: "Suggest details with Claude" }).click();

  // While it works, what it is doing now, under it what it has done.
  await expect(page.getByRole("status")).toContainText(/Searching the web for “Nothing book”…|Reading saltmarshbooks\.example…/);
  await expect(page.getByRole("list", { name: "What was done" })).toContainText("Searched the catalogues by ISBN 9780306406157: nothing found");

  // What the web gave names the page it is from, and what the page does not print is left out.
  const found = page.getByRole("region", { name: "Suggested details" });
  await expect(found.getByText("Read from 1 page of the book and found on the web. Nothing is saved yet.")).toBeVisible();
  await expect(found.getByRole("checkbox")).toHaveCount(3);
  await expect(found.getByRole("listitem").filter({ hasText: "Publisher" })).toContainText("Saltmarsh Books");
  await expect(found.getByRole("link", { name: "saltmarshbooks.example" }).first()).toHaveAttribute(
    "href",
    "https://www.saltmarshbooks.example/the-quiet-tide",
  );
  await expect(found.getByRole("checkbox", { name: /ISBN/ })).toHaveCount(0);

  // The steps it took wait behind one line.
  await found.getByText("What Claude did").click();
  const steps = found.getByRole("list", { name: "What was done" }).getByRole("listitem");
  await expect(steps).toHaveText([
    "Read page 1 of the book",
    "Searched the catalogues by ISBN 9780306406157: nothing found",
    "Searched the web for “Nothing book”: 1 page",
    "Read saltmarshbooks.example",
  ]);
  await found.getByRole("button", { name: "Save 3 details" }).click();
  await expect(page.getByText("Saltmarsh Books")).toBeVisible();
});

test("makes the EPUB a book lacks, and an AZW3 from it", async ({ page, request }) => {
  const book = await addBook(request, "tide-tables.pdf");
  await page.goto(`/books/${book.id}`);
  const files = page.getByRole("listitem");
  await expect(files.filter({ hasText: "EPUB" })).toContainText("None yet.");
  await page.getByRole("button", { name: "Make one" }).click();
  await expect(notice(page, "Made an AZW3 for the Kindle")).toBeVisible();
  await expect(page.getByRole("link", { name: "Download EPUB" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Download AZW3" })).toBeVisible();
  await expect(page.getByText("None yet.")).toHaveCount(0);
});

test("offers the restore once converting finds that the pages cannot be read", async ({ page, request }) => {
  const book = await addBook(request, "handbook.pdf");
  await page.goto(`/books/${book.id}`);
  await page.getByRole("button", { name: "Make one" }).click();
  await expect(page.getByRole("alert")).toContainText("its pages look like scans");
  await expect(page.getByRole("link", { name: "Make one with Claude…" })).toBeVisible();
});

test("sends a scanned book to be restored, and offers nothing while editing or to a full book", async ({ page, request }) => {
  const scanned = await addBook(request, "soundings.pdf");
  await page.goto(`/books/${scanned.id}`);
  await expect(page.getByRole("link", { name: "Make one with Claude…" })).toHaveAttribute("href", `/books/${scanned.id}/restore`);

  await page.goto(`/books/${scanned.id}/edit`);
  await expect(page.getByRole("button", { name: "Find cover online" })).toBeVisible();
  await expect(page.getByText("None yet.")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Find a cover" })).toHaveCount(0);

  const whole = await addBook(request, "kindred.epub");
  await page.goto(`/books/${whole.id}`);
  await expect(page.getByRole("link", { name: "Download EPUB" })).toBeVisible();
  await expect(page.getByText("None yet.")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Suggest details with Claude" })).toHaveCount(0);
});
