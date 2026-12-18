import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { chromium, type BrowserContext, type Page } from "playwright";

import * as vault from "./vault.ts";

interface Env {
  base: string;
  email: string;
  password: string;
  itemPassword: string;
  out: string;
}

interface Session {
  storageState: Awaited<ReturnType<BrowserContext["storageState"]>>;
  sessionStorage: Record<string, string>;
}

type Command = (page: Page, env: Env) => Promise<Record<string, unknown>>;

const commands: Record<string, Command> = {
  register: async (page, env) => {
    await vault.register(page, env.base, env.email, env.password);
    return {};
  },
  seed: async (page, env) => {
    await vault.logIn(page, env.base, env.email, env.password);
    await vault.createLogin(page, env.itemPassword);
    await vault.uploadAttachment(page);
    await saveSession(page, env);
    return { attachment_sha256: vault.sha256(vault.ATTACHMENT_BYTES) };
  },
  mutate: async (page, env) => {
    await vault.logIn(page, env.base, env.email, env.password);
    await vault.changePassword(page, env.itemPassword);
    await vault.deleteAttachment(page);
    return {};
  },
  check: async (page, env) => {
    await vault.logIn(page, env.base, env.email, env.password);
    return {
      password: await vault.readPassword(page),
      attachment_sha256: await vault.attachmentSha256(page),
    };
  },
  "check-session": async (page, env) => {
    await vault.unlock(page, env.base, env.password);
    return {};
  },
};

// sessionStorage holds the web vault's tokens, and storageState does not capture it.
async function saveSession(page: Page, env: Env) {
  const session: Session = {
    storageState: await page.context().storageState(),
    sessionStorage: JSON.parse(await page.evaluate(() => JSON.stringify(sessionStorage))),
  };
  await writeFile(sessionFile(env), JSON.stringify(session));
}

async function describe(page: Page): Promise<string> {
  try {
    return await page.locator("body").ariaSnapshot({ timeout: 5_000 });
  } catch {
    return "(no page snapshot)";
  }
}

async function restoreSession(env: Env): Promise<Session> {
  return JSON.parse(await readFile(sessionFile(env), "utf8")) as Session;
}

function sessionFile(env: Env) {
  return join(env.out, "session.json");
}

function required(name: string): string {
  const v = process.env[name];
  if (!v) {
    throw new Error(`${name} is not set`);
  }
  return v;
}

async function run(name: string): Promise<Record<string, unknown>> {
  const command = commands[name];
  if (!command) {
    throw new Error(
      `unknown command ${JSON.stringify(name)}; one of ${Object.keys(commands).join(", ")}`,
    );
  }
  const env: Env = {
    base: required("VAULTWARDEN_URL"),
    email: required("VAULTWARDEN_EMAIL"),
    password: required("VAULTWARDEN_PASSWORD"),
    itemPassword: process.env.ITEM_PASSWORD ?? "",
    out: process.env.OUT_DIR ?? "/out",
  };
  const session = name === "check-session" ? await restoreSession(env) : undefined;

  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({
      ignoreHTTPSErrors: true,
      storageState: session?.storageState,
    });
    if (session) {
      await context.addInitScript(
        ({ origin, entries }) => {
          if (location.origin === origin) {
            for (const [k, v] of Object.entries(entries)) {
              sessionStorage.setItem(k, v);
            }
          }
        },
        { origin: new URL(env.base).origin, entries: session.sessionStorage },
      );
    }
    const timeout = 60_000;
    context.setDefaultTimeout(timeout);
    await context.tracing.start({ screenshots: true, snapshots: true });
    const page = await context.newPage();
    try {
      return await command(page, env);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      throw new Error(`${message}\n--- ${page.url()}\n${await describe(page)}`);
    } finally {
      await context.tracing.stop({ path: join(env.out, `trace-${name}.zip`) });
    }
  } finally {
    await browser.close();
  }
}

try {
  console.log(JSON.stringify(await run(process.argv[2] ?? "")));
} catch (err) {
  console.error(err instanceof Error ? err.message : String(err));
  process.exit(1);
}
