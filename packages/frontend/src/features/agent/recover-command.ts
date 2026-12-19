export const FALLBACK_AGENT_IMAGE = "backuperrr-agent:latest";

export type RecoverTarget = "in-place" | "folder";
export type RecoverRepo = "gateway" | "storage" | "copy";

export interface RecoverCommandInput {
  name: string;
  image: string;
  snapshotId: string;
  target: RecoverTarget;
  repo: RecoverRepo;
  sources: string[];
}

const PLAIN_SHELL_ARG = /^[A-Za-z0-9._/:@=+-]+$/;

function shellArg(s: string): string {
  return PLAIN_SHELL_ARG.test(s) ? s : `'${s.replaceAll("'", "'\\''")}'`;
}

export function recoverCommand({
  name,
  image,
  snapshotId,
  target,
  repo,
  sources,
}: RecoverCommandInput): string {
  const docker = [
    "docker run --rm -it --user 0:0",
    `-v "$PWD/${name}-recovery.age:/in/kit.age:ro"`,
    `-v "$PWD/operator.key:/in/operator.key:ro"`,
  ];
  if (repo !== "gateway") {
    docker.push(
      `-v "$HOME/.config/rclone:/config/rclone:ro" -e RCLONE_CONFIG=/config/rclone/rclone.conf`,
    );
  }
  docker.push(target === "in-place" ? "-v /:/host" : `-v "$PWD/${name}-restored:/target"`);
  docker.push(`${shellArg(image)} recover`);

  const flags = [
    "--kit /in/kit.age --identity /in/operator.key",
    `--snapshot ${shellArg(snapshotId)} --root ${target === "in-place" ? "/host" : "/target"}`,
  ];
  if (repo !== "gateway") {
    flags.push(`--repo ${repo}`);
  }
  if (sources.length > 0) {
    flags.push(sources.map((s) => `--source ${shellArg(s)}`).join(" "));
  }
  return [...docker.map((l, i) => (i === 0 ? l : `  ${l}`)), ...flags.map((l) => `    ${l}`)].join(
    " \\\n",
  );
}

const TOOL_DRIVERS = ["postgres"];

export interface ReportedSource {
  name: string;
  driver: string;
}

export function reportedSources(configJson: string | undefined): ReportedSource[] {
  if (!configJson) {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(configJson);
    if (typeof parsed !== "object" || parsed === null || !("sources" in parsed)) {
      return [];
    }
    const { sources } = parsed;
    if (!Array.isArray(sources)) {
      return [];
    }
    return sources.flatMap((s: unknown) =>
      typeof s === "object" && s !== null && "name" in s && typeof s.name === "string"
        ? [{ name: s.name, driver: "driver" in s && typeof s.driver === "string" ? s.driver : "" }]
        : [],
    );
  } catch {
    return [];
  }
}

export function reportedSourceNames(configJson: string | undefined): string[] {
  return reportedSources(configJson).map((s) => s.name);
}

/** The agent-<driver> image next to baseImage: same registry and tag, a digest is dropped. */
export function driverImage(baseImage: string, driver: string): string {
  const ref = baseImage.split("@")[0];
  const slash = ref.lastIndexOf("/");
  const colon = ref.lastIndexOf(":");
  return colon > slash ? `${ref.slice(0, colon)}-${driver}${ref.slice(colon)}` : `${ref}-${driver}`;
}

export interface AgentImageChoice {
  image: string;
  warning?: string;
}

export function agentImageFor(drivers: string[], baseImage: string): AgentImageChoice {
  const needed = TOOL_DRIVERS.filter((d) => drivers.includes(d));
  if (needed.length === 0) {
    return { image: baseImage };
  }
  if (needed.length === 1) {
    return { image: driverImage(baseImage, needed[0]) };
  }
  return {
    image: baseImage,
    warning: `No shipped image has the tools for ${needed.join(" and ")} together. Restore one source at a time with the matching ${needed.map((d) => driverImage(baseImage, d)).join(" or ")}.`,
  };
}
