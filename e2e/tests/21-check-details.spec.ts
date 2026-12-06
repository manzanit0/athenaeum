import { expect, test } from "@playwright/test";
import { addBook, notice } from "./helpers";

test("checks the details of a book against its pages and puts the chosen ones into the form", async ({ page, request }) => {
  await request.put("/api/restore/key", { data: { key: "sk-ant-test" } });
  const book = await addBook(request, "lead-line.pdf");
  await request.patch(`/api/books/${book.id}`, { data: { publisher: "Pendeen", published: "1979", language: "en" } });
  await page.goto(`/books/${book.id}/edit`);
  await page.getByRole("button", { name: "Check details with Claude" }).click();

  // What agrees is one sentence; what differs is a row each, with its source.
  const found = page.getByRole("region", { name: "What the check found" });
  await expect(found.getByText("The title, author and language match the book. Nothing is changed yet.")).toBeVisible();
  await expect(found.getByRole("listitem").filter({ hasText: "Pendeen Press" })).toContainText("Open Library, by ISBN · Instead of “Pendeen”");

  // A value for an empty field is ticked; one that replaces what is written down is not.
  await expect(found.getByRole("checkbox", { name: /ISBN 9780306406157/ })).toBeChecked();
  await expect(found.getByRole("checkbox", { name: /Pendeen Press/ })).not.toBeChecked();
  await expect(found.getByRole("button", { name: "Use 3 details in the form" })).toBeVisible();
  await found.getByRole("button", { name: "Tick all" }).click();
  await found.getByRole("button", { name: "Use 5 details in the form" }).click();

  // The form holds them, unsaved, each with what it took the place of.
  await expect(found).toHaveCount(0);
  await expect(page.getByLabel("Publisher")).toHaveValue("Pendeen Press");
  await expect(page.getByText("Was “Pendeen” · Open Library, by ISBN")).toBeVisible();
  await expect(page.getByLabel("ISBN")).toHaveValue("9780306406157");
  await expect(page.getByText("Was empty · Copyright page, page 1")).toBeVisible();
  // A book filed nowhere is filed too, by Claude's own choice.
  await expect(page.getByText(/Was empty · Chosen by Claude/)).toBeVisible();
  await expect(page.getByText("This book is not filed under a category yet.")).toHaveCount(0);
  await expect(page.getByText("5 details from the check, not saved yet")).toBeVisible();
  expect((await (await request.get(`/api/books/${book.id}`)).json()).publisher).toBe("Pendeen");

  // They come out again in one press.
  await page.getByRole("button", { name: "Take them out" }).click();
  await expect(page.getByLabel("Publisher")).toHaveValue("Pendeen");
  await expect(page.getByLabel("ISBN")).toHaveValue("");
  await expect(page.getByText("This book is not filed under a category yet.")).toBeVisible();

  // Saving is the form's own.
  await page.getByRole("button", { name: "Check details with Claude" }).click();
  await found.getByRole("checkbox", { name: /Pendeen Press/ }).check();
  await found.getByRole("button", { name: "Use 4 details in the form" }).click();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(notice(page, "Changes saved")).toBeVisible();
  await expect(page).toHaveURL(`/books/${book.id}`);
  await expect(page.getByText("Pendeen Press")).toBeVisible();
  await expect(page.getByText("1979")).toBeVisible();
});

test("says so when the details of a book match it", async ({ page, request }) => {
  await request.put("/api/restore/key", { data: { key: "sk-ant-test" } });
  const book = await addBook(request, "lead-line.pdf");
  await page.goto(`/books/${book.id}`);
  await page.getByRole("button", { name: "Suggest details with Claude" }).click();
  await page.getByRole("button", { name: "Save 6 details" }).click();
  await expect(notice(page, "Saved 6 details")).toBeVisible();

  await page.goto(`/books/${book.id}/edit`);
  await page.getByRole("button", { name: "Check details with Claude" }).click();
  await expect(page.getByRole("status").filter({ hasText: "match the book." })).toBeVisible();
  await expect(page.getByRole("region", { name: "What the check found" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Check again" })).toBeVisible();
});
