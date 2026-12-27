import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { recordNotice, type LoggedNotice } from './noticeLog';

const NOTICE: LoggedNotice = { kind: 'overuse', accountId: 'claude', windowId: 'claude-7d', step: 1 };

function tempFile(): string {
  return path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'notice-log-')), 'pace-notices.jsonl');
}

function lines(file: string): string[] {
  return fs.readFileSync(file, 'utf8').trimEnd().split('\n');
}

test('one line per notification, with the step only for an over-use, owner-only', () => {
  const file = tempFile();
  recordNotice(file, NOTICE, 90, new Date('2026-12-27T10:00:00Z'));
  recordNotice(file, { kind: 'today', accountId: 'codex-1', windowId: 'codex-7d' }, 90, new Date('2026-12-27T10:05:00Z'));
  assert.deepEqual(lines(file), [
    '{"at":"2026-12-27T10:00:00.000Z","kind":"overuse","accountId":"claude","windowId":"claude-7d","step":1}',
    '{"at":"2026-12-27T10:05:00.000Z","kind":"today","accountId":"codex-1","windowId":"codex-7d"}',
  ]);
  if (process.platform !== 'win32') assert.equal(fs.statSync(file).mode & 0o777, 0o600);
});

test('lines older than the retention go, the others stay as they are', () => {
  const file = tempFile();
  recordNotice(file, NOTICE, 90, new Date('2026-09-01T10:00:00Z'));
  recordNotice(file, NOTICE, 90, new Date('2026-10-15T10:00:00Z'));
  recordNotice(file, NOTICE, 90, new Date('2026-12-27T10:00:00Z'));
  assert.deepEqual(lines(file).map((l) => l.slice(7, 17)), ['2026-10-15', '2026-12-27']);
  assert.deepEqual(fs.readdirSync(path.dirname(file)), ['pace-notices.jsonl']);
});

test('a line cut by a crash goes with the next notification', () => {
  const file = tempFile();
  fs.writeFileSync(file, '{"at":"2026-12-26T10:00:00.000Z","kind":"overuse"}\n{"at":"2026-12-2');
  recordNotice(file, NOTICE, 90, new Date('2026-12-27T10:00:00Z'));
  const got = lines(file);
  assert.equal(got.length, 2);
  assert.equal((JSON.parse(got[1] ?? '') as { step: number }).step, 1);
});

test('a file that cannot be written throws: the caller logs it, the notification was shown', () => {
  assert.throws(() => { recordNotice(path.join(tempFile(), 'missing', 'x.jsonl'), NOTICE, 90, new Date()); });
});
