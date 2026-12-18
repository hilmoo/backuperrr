import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";

import type { Locator, Page } from "playwright";

export const ITEM_NAME = "backuperrr e2e";
export const ATTACHMENT_NAME = "e2e.bin";
export const ATTACHMENT_BYTES = Buffer.from("backuperrr vaultwarden attachment\n");

export function sha256(b: Buffer): string {
  return createHash("sha256").update(b).digest("hex");
}

const masterPassword = (page: Page) => page.getByRole("textbox", { name: /^Master password \*/ });
const addButton = (page: Page) => page.getByRole("button", { name: "Add", exact: true });
const itemDialog = (page: Page) => page.getByRole("dialog", { name: /^(View|Edit|Add) login$/ });
const attachmentDialog = (page: Page) => page.getByRole("dialog", { name: "Add attachment" });

export async function register(page: Page, base: string, email: string, password: string) {
  await page.goto(`${base}/#/signup`);
  await page.getByRole("textbox", { name: /^Email address/ }).fill(email);
  await page.getByRole("button", { name: "Continue" }).click();
  await masterPassword(page).fill(password);
  await page.getByRole("textbox", { name: /^Confirm master password \*/ }).fill(password);
  await page.getByRole("checkbox", { name: /known data breaches/ }).uncheck();
  await page.getByRole("button", { name: "Create account" }).click();
  await page.getByText("Your new account has been created").waitFor();
}

export async function logIn(page: Page, base: string, email: string, password: string) {
  await page.goto(`${base}/#/login`);
  await page.getByRole("textbox", { name: /^Email address/ }).fill(email);
  await page.getByRole("button", { name: "Continue" }).click();
  await masterPassword(page).fill(password);
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await reachVault(page);
}

// Unlock decrypts locally, then syncs with the stored tokens: a server that no longer verifies
// them logs the session out and the vault is never reached.
export async function unlock(page: Page, base: string, password: string) {
  await page.goto(`${base}/#/vault`);
  await masterPassword(page).fill(password);
  await page.getByRole("button", { name: "Unlock" }).click();
  await reachVault(page);
}

// reachVault dismisses the onboarding screens the web vault shows after a login in a new browser.
async function reachVault(page: Page) {
  const interstitials = [
    page.getByRole("button", { name: "Add it later" }),
    page.getByRole("link", { name: "Skip to web app" }),
    page.getByRole("dialog").getByRole("button", { name: "Skip" }),
  ];
  const maxScreens = 5;
  for (let i = 0; i < maxScreens; i++) {
    await interstitials
      .reduce((any, l) => any.or(l), addButton(page))
      .first()
      .waitFor();
    if (await addButton(page).isVisible()) {
      return;
    }
    for (const l of interstitials) {
      if (await l.isVisible()) {
        await l.click();
        break;
      }
    }
  }
  throw new Error("the vault did not appear after the onboarding screens");
}

export async function createLogin(page: Page, password: string) {
  await addButton(page).click();
  await page.getByRole("menuitem", { name: "Login" }).click();
  const d = page.getByRole("dialog", { name: "Add login" });
  await d.getByRole("textbox", { name: /^Item name/ }).fill(ITEM_NAME);
  await d.getByRole("textbox", { name: "Username" }).fill("e2e");
  await d.getByRole("textbox", { name: "Password", exact: true }).fill(password);
  await d.getByRole("button", { name: "Save" }).click();
  await page.getByRole("dialog", { name: "View login" }).waitFor();
  await closeItem(page);
}

async function openItem(page: Page): Promise<Locator> {
  await page.getByRole("button", { name: ITEM_NAME, exact: true }).click();
  const d = page.getByRole("dialog", { name: "View login" });
  await d.getByRole("heading", { name: "Item history" }).waitFor();
  return d;
}

async function editItem(page: Page): Promise<Locator> {
  await (await openItem(page)).getByRole("button", { name: "Edit" }).click();
  const d = page.getByRole("dialog", { name: "Edit login" });
  await d.waitFor();
  return d;
}

export async function uploadAttachment(page: Page) {
  await (await editItem(page)).getByRole("button", { name: "Attachments" }).click();
  const d = attachmentDialog(page);
  await d.locator("input[type=file]").setInputFiles({
    name: ATTACHMENT_NAME,
    mimeType: "application/octet-stream",
    buffer: ATTACHMENT_BYTES,
  });
  await d.getByRole("button", { name: "Upload" }).click();
  await d.waitFor({ state: "hidden" });
  await closeItem(page);
}

export async function changePassword(page: Page, password: string) {
  const d = await editItem(page);
  await d.getByRole("textbox", { name: "Password", exact: true }).fill(password);
  await d.getByRole("button", { name: "Save" }).click();
  await page.getByRole("dialog", { name: "View login" }).waitFor();
  await closeItem(page);
}

export async function deleteAttachment(page: Page) {
  await (await editItem(page)).getByRole("button", { name: "Attachments" }).click();
  const d = attachmentDialog(page);
  await d.getByRole("button", { name: `Delete attachment ${ATTACHMENT_NAME}` }).click();
  await page
    .getByRole("dialog", { name: "Delete attachment" })
    .getByRole("button", { name: "Yes" })
    .click();
  await d.waitFor({ state: "hidden" });
  await closeItem(page);
}

export async function readPassword(page: Page): Promise<string> {
  const value = await (
    await editItem(page)
  )
    .getByRole("textbox", { name: "Password", exact: true })
    .inputValue();
  await closeItem(page);
  return value;
}

// attachmentSha256 is null when the item has no attachment.
export async function attachmentSha256(page: Page): Promise<string | null> {
  const d = await openItem(page);
  const download = d.getByRole("button", { name: `Download ${ATTACHMENT_NAME}` });
  if ((await download.count()) === 0) {
    await closeItem(page);
    return null;
  }
  const [file] = await Promise.all([page.waitForEvent("download"), download.click()]);
  const sum = sha256(await readFile(await file.path()));
  await closeItem(page);
  return sum;
}

async function closeItem(page: Page) {
  const d = itemDialog(page);
  await d.getByRole("button", { name: "Close" }).first().click();
  await d.waitFor({ state: "hidden" });
}
