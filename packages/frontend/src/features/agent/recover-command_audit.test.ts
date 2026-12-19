import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { recoverCommand, reportedSourceNames } from "./recover-command";

const dirs: string[] = [];

afterEach(() => {
  for (const d of dirs.splice(0)) {
    rmSync(d, { recursive: true, force: true });
  }
});

/** Runs cmd in sh with docker stubbed to print its arguments, one per line. */
function runWithStubDocker(cmd: string): string[] {
  const out = execFileSync("sh", ["-c", `docker() { printf '%s\\n' "$@"; }\n${cmd}`], {
    encoding: "utf8",
  });
  return out.trimEnd().split("\n");
}

describe("TestAudit_AgentReportedSourceNameInjectsShellIntoRecoverCommand", () => {
  it("keeps an agent-reported source name a single --source argument", () => {
    const dir = mkdtempSync(join(tmpdir(), "audit-recover-"));
    dirs.push(dir);
    const marker = join(dir, "pwned");
    const configJson = JSON.stringify({
      sources: [{ name: `db;touch ${marker}`, driver: "sqlite" }],
    });

    const cmd = recoverCommand({
      name: "web",
      image: "backuperrr-agent:1.0",
      snapshotId: "0123456789abcdef",
      target: "in-place",
      repo: "gateway",
      sources: reportedSourceNames(configJson),
    });
    const args = runWithStubDocker(cmd);

    expect(existsSync(marker), "the pasted command ran a second shell command").toBe(false);
    expect(args.at(-1)).toBe(`db;touch ${marker}`);
  });
});
