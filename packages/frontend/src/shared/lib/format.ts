import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { CronExpressionParser } from "cron-parser";
import cronstrue from "cronstrue";

const UNITS = ["B", "KiB", "MiB", "GiB", "TiB"];
const BYTE_STEP = 1024;
const MINUTE = 60;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

export function toDate(ts: Timestamp | undefined): Date | undefined {
  return ts ? timestampDate(ts) : undefined;
}

export function formatDate(ts: Timestamp | undefined): string {
  return ts ? timestampDate(ts).toLocaleString() : "—";
}

/** Formats how long ago a moment was, e.g. "5 min ago". */
export function formatAgo(ts: Timestamp | undefined, now: Date = new Date()): string {
  if (!ts) {
    return "never";
  }
  const seconds = Math.round((now.getTime() - timestampDate(ts).getTime()) / 1000);
  if (seconds < MINUTE) {
    return "just now";
  }
  if (seconds < HOUR) {
    return `${Math.floor(seconds / MINUTE)} min ago`;
  }
  if (seconds < DAY) {
    return `${Math.floor(seconds / HOUR)} h ago`;
  }
  return `${Math.floor(seconds / DAY)} d ago`;
}

export function formatBytes(value: bigint | number | undefined): string {
  if (value === undefined) {
    return "—";
  }
  let n = Number(value);
  let unit = 0;
  while (n >= BYTE_STEP && unit < UNITS.length - 1) {
    n /= BYTE_STEP;
    unit++;
  }
  return `${unit === 0 ? n : n.toFixed(1)} ${UNITS[unit]}`;
}

export function formatDuration(ms: bigint | number | undefined): string {
  if (ms === undefined) {
    return "—";
  }
  const seconds = Number(ms) / 1000;
  if (seconds < MINUTE) {
    return `${seconds.toFixed(1)} s`;
  }
  return `${Math.floor(seconds / MINUTE)} min ${Math.round(seconds % MINUTE)} s`;
}

export function formatSeconds(seconds: number | undefined): string {
  if (!seconds) {
    return "—";
  }
  if (seconds % DAY === 0) {
    return `${seconds / DAY} d`;
  }
  if (seconds % HOUR === 0) {
    return `${seconds / HOUR} h`;
  }
  return `${Math.round(seconds / MINUTE)} min`;
}

/** Describes a cron expression in words, or returns undefined when it does not parse. */
export function describeCron(expr: string): string | undefined {
  try {
    return cronstrue.toString(expr, { use24HourTimeFormat: true });
  } catch {
    return undefined;
  }
}

/** The next time a cron expression fires, in the browser's time zone. */
export function nextCronRun(expr: string, from: Date = new Date()): Date | undefined {
  try {
    return CronExpressionParser.parse(expr, { currentDate: from }).next().toDate();
  } catch {
    return undefined;
  }
}

export function shortId(id: string | undefined): string {
  return id ? id.slice(0, 8) : "—";
}
