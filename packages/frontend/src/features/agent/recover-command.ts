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
  docker.push(`${image} recover`);

  const flags = [
    "--kit /in/kit.age --identity /in/operator.key",
    `--snapshot ${snapshotId} --root ${target === "in-place" ? "/host" : "/target"}`,
  ];
  if (repo !== "gateway") {
    flags.push(`--repo ${repo}`);
  }
  if (sources.length > 0) {
    flags.push(sources.map((s) => `--source ${s}`).join(" "));
  }
  return [...docker.map((l, i) => (i === 0 ? l : `  ${l}`)), ...flags.map((l) => `    ${l}`)].join(
    " \\\n",
  );
}

export function reportedSourceNames(configJson: string | undefined): string[] {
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
        ? [s.name]
        : [],
    );
  } catch {
    return [];
  }
}
