import { describe, expect, it } from "vitest";
import {
  agentImageFor,
  driverImage,
  recoverCommand,
  reportedSourceNames,
  reportedSources,
} from "./recover-command";

describe("recoverCommand", () => {
  it("restores in place through the gateway by default", () => {
    expect(
      recoverCommand({
        name: "web",
        image: "backuperrr-agent:1.0",
        snapshotId: "abc123",
        target: "in-place",
        repo: "gateway",
        sources: [],
      }),
    ).toBe(`docker run --rm -it --user 0:0 \\
  -v "$PWD/web-recovery.age:/in/kit.age:ro" \\
  -v "$PWD/operator.key:/in/operator.key:ro" \\
  -v /:/host \\
  backuperrr-agent:1.0 recover \\
    --kit /in/kit.age --identity /in/operator.key \\
    --snapshot abc123 --root /host`);
  });

  it("mounts rclone config for storage, restores into a folder and limits sources", () => {
    const cmd = recoverCommand({
      name: "web",
      image: "img",
      snapshotId: "abc123",
      target: "folder",
      repo: "storage",
      sources: ["db", "uploads"],
    });
    expect(cmd).toContain(`-v "$HOME/.config/rclone:/config/rclone:ro"`);
    expect(cmd).toContain(`-v "$PWD/web-restored:/target"`);
    expect(cmd).toContain("--root /target");
    expect(cmd).toContain("--repo storage");
    expect(cmd).toContain("--source db --source uploads");
    expect(cmd).not.toContain("-v /:/host");
  });
});

describe("reportedSourceNames", () => {
  it("reads source names and tolerates bad input", () => {
    expect(reportedSourceNames('{"sources":[{"name":"db"},{"name":"files"}]}')).toEqual([
      "db",
      "files",
    ]);
    expect(reportedSourceNames("not json")).toEqual([]);
    expect(reportedSourceNames(undefined)).toEqual([]);
  });
});

describe("driverImage", () => {
  it("keeps registry and tag, and drops a digest", () => {
    expect(driverImage("backuperrr-agent:latest", "postgres")).toBe(
      "backuperrr-agent-postgres:latest",
    );
    expect(driverImage("registry:5000/team/backuperrr-agent:1.2", "postgres")).toBe(
      "registry:5000/team/backuperrr-agent-postgres:1.2",
    );
    expect(driverImage("registry:5000/backuperrr-agent", "postgres")).toBe(
      "registry:5000/backuperrr-agent-postgres",
    );
    expect(driverImage("backuperrr-agent:1.2@sha256:abc", "postgres")).toBe(
      "backuperrr-agent-postgres:1.2",
    );
  });
});

describe("agentImageFor", () => {
  it("picks the image whose tools the sources need", () => {
    expect(agentImageFor(["files", "sqlite"], "backuperrr-agent:1.0")).toEqual({
      image: "backuperrr-agent:1.0",
    });
    expect(agentImageFor(["files", "postgres"], "backuperrr-agent:1.0")).toEqual({
      image: "backuperrr-agent-postgres:1.0",
    });
    expect(agentImageFor([], "backuperrr-agent:1.0")).toEqual({ image: "backuperrr-agent:1.0" });
  });
});

describe("reportedSources", () => {
  it("reads names and drivers", () => {
    expect(
      reportedSources('{"sources":[{"name":"db","driver":"postgres"},{"name":"files"}]}'),
    ).toEqual([
      { name: "db", driver: "postgres" },
      { name: "files", driver: "" },
    ]);
  });
});
