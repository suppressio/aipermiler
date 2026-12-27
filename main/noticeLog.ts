// main/noticeLog.ts — the pace notifications shown, one JSON line each (HYP#513).
// The core's pacing log (docs/CORE-CLI.md) lets the pacing be computed again later: it
// tells which alerts were due, this file which ones the user saw. Nothing in the app
// reads it. Pure of electron: main.ts gives the path in userData.

import fs from 'node:fs';
import type { PaceNotice } from './paceNotices';

export interface LoggedNotice {
  /** 'today' is today's pace alert (docs/PACING.md D-3.17); the others as in paceNotices.ts. */
  kind: PaceNotice['kind'] | 'today';
  accountId: string;
  windowId: string;
  /** Over-use only (D-3.31). */
  step?: number;
}

const DAY_MS = 24 * 60 * 60 * 1000;

/**
 * Adds the notification to the file, without the lines older than retentionDays or cut by
 * a crash. A few lines a day: the whole file is rewritten, through a temporary one.
 */
export function recordNotice(file: string, notice: LoggedNotice, retentionDays: number, now: Date): void {
  const oldest = now.getTime() - retentionDays * DAY_MS;
  const kept = readLines(file).filter((line) => timeOf(line) >= oldest);
  const { kind, accountId, windowId, step } = notice;
  kept.push(JSON.stringify({ at: now.toISOString(), kind, accountId, windowId, step }));
  const temp = `${file}.tmp-${String(process.pid)}`;
  try {
    fs.writeFileSync(temp, `${kept.join('\n')}\n`, { mode: 0o600 });
    fs.renameSync(temp, file);
  } catch (error) {
    fs.rmSync(temp, { force: true });
    throw error;
  }
}

function readLines(file: string): string[] {
  try {
    return fs.readFileSync(file, 'utf8').split('\n');
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return [];
    throw error;
  }
}

/** NaN, never kept, for a line that is not whole. */
function timeOf(line: string): number {
  try {
    return Date.parse((JSON.parse(line) as { at: string }).at);
  } catch {
    return NaN;
  }
}
