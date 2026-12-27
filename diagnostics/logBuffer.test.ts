// diagnostics/logBuffer.test.ts — the main process's logging must survive a console
// nobody reads any more (HYP#359: a second instance started with stdout piped to a command
// that exited at once died on console.error with EPIPE; in Electron an uncaught exception
// is a blocking "JavaScript error in the main process" dialog). Real pipes, no mock: a
// child process whose stdout and stderr the parent stops reading, and which logs from there.
// The child is the Node that runs the tests, on the compiled module: Electron itself needs
// a display.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawn, type ChildProcess } from 'node:child_process';
import { Readable } from 'node:stream';
import path from 'node:path';
import type { LogEntry } from './logBuffer';

// Compiled test: dist/diagnostics/logBuffer.test.js, the module next to it.
const MODULE = path.join(__dirname, 'logBuffer.js');
// The child has this long to log and exit; then it is killed and the test fails.
const WATCHDOG_MS = 10_000;

// unguarded: as before the fix. guarded: the fix, then a clean exit. guarded-bug: the
// fix, then an uncaught exception unrelated to the console.
type Mode = 'unguarded' | 'guarded' | 'guarded-bug';

// What the child does, as main.ts starts: the console is captured, the guard (when any)
// is installed before the first line. The end of stdin is the parent's "go"; fd 3, the
// pipe the parent still reads, is its only way back.
const CHILD = `
const fs = require('node:fs');
const { LogBuffer, captureConsole, ignoreConsoleWriteErrors } = require(process.argv[1]);
const mode = process.argv[2];
const guarded = mode !== 'unguarded';

const buffer = new LogBuffer(10);
captureConsole(buffer);
if (guarded) ignoreConsoleWriteErrors();

// What the guard swallowed: the test must see that the writes really failed. Only with
// the guard: a listener of its own would keep the unguarded child alive.
const failed = { stdout: [], stderr: [] };
const firstFailure = guarded ? ['stdout', 'stderr'].map((name) => new Promise((resolve) => {
  process[name].on('error', (err) => { failed[name].push(err.code); resolve(name); });
})) : [];

process.stdin.resume();
process.stdin.on('end', async () => {
  // More than one round: Node's console absorbs the first write error of a stream by
  // itself, the ones after it are the uncaught exception.
  for (let round = 1; round <= 3; round++) {
    console.error('[main] usage read failed:', new Error('round ' + round));
    console.warn('[main] core unavailable');
    console.log('[main] still running');
    await new Promise((resolve) => { setTimeout(resolve, 20); });
  }
  if (!guarded) return;
  Promise.all(firstFailure).then(() => {
    fs.writeSync(3, JSON.stringify({ failed, log: buffer.list() }));
    if (mode === 'guarded-bug') setImmediate(() => { throw new Error('synthetic bug'); });
  });
});
`;

interface ChildReport {
  /** Error code of every write error seen on each log stream. */
  failed: { stdout: string[]; stderr: string[] };
  log: LogEntry[];
}

interface Run {
  code: number | null;
  /** What the child wrote on fd 3: '' if it never got that far. */
  report: string;
}

function runChild(mode: Mode): Promise<Run> {
  return new Promise((resolve, reject) => {
    // stdin: the "go". stdout, stderr: pipes whose reader goes away at once. fd 3: the way back.
    const child: ChildProcess = spawn(process.execPath, ['-e', CHILD, MODULE, mode], { stdio: ['pipe', 'pipe', 'pipe', 'pipe'] });
    const { stdin, stdout, stderr } = child;
    const back = child.stdio[3];
    if (!stdin || !stdout || !stderr || !(back instanceof Readable)) {
      child.kill('SIGKILL');
      reject(new Error('expected four pipes around the child'));
      return;
    }

    let report = '';
    back.setEncoding('utf8').on('data', (chunk: string) => { report += chunk; });

    const watchdog = setTimeout(() => { child.kill('SIGKILL'); }, WATCHDOG_MS);
    child.once('error', (err) => { clearTimeout(watchdog); reject(err); });
    child.once('close', (code) => { clearTimeout(watchdog); resolve({ code, report }); });

    // Both read ends go first: the child is told to log only once they are really closed,
    // so that its first line is written to pipes nobody reads.
    let closed = 0;
    for (const pipe of [stdout, stderr]) {
      pipe.once('close', () => {
        closed += 1;
        if (closed === 2) stdin.end();
      });
      pipe.destroy();
    }
  });
}

test('without ignoreConsoleWriteErrors, a log line on a pipe nobody reads is an uncaught exception', async () => {
  // The failure of HYP#359, and the proof that this harness still reproduces it.
  const { code } = await runChild('unguarded');
  // 1 is Node's exit code for an uncaught exception; null would be the watchdog's kill.
  assert.equal(code, 1, 'the child survived its console.error: the harness no longer reproduces the failure');
});

test('ignoreConsoleWriteErrors: logging on closed pipes goes on, keeps the lines in the buffer and exits 0', async () => {
  const { code, report } = await runChild('guarded');
  assert.equal(code, 0, `the child was stopped instead of going on (code ${String(code)})`);
  assert.notEqual(report, '', 'the child exited without a report: its log writes did not fail');
  const json: unknown = JSON.parse(report);
  const seen = json as ChildReport;
  assert.ok(seen.failed.stdout.includes('EPIPE'), `stdout did not fail: ${report}`);
  assert.ok(seen.failed.stderr.includes('EPIPE'), `stderr did not fail: ${report}`);
  assert.deepEqual(seen.log.map((entry) => [entry.level, entry.message]), [1, 2, 3].flatMap((round) => [
    ['error', `[main] usage read failed: round ${String(round)}`],
    ['warn', '[main] core unavailable'],
  ]));
});

test('ignoreConsoleWriteErrors swallows only the write errors: an uncaught exception after them still kills the process', async () => {
  const { code, report } = await runChild('guarded-bug');
  assert.notEqual(report, '', 'the child died before its report: on the log writes, not on the bug');
  assert.equal(code, 1, 'the uncaught exception that followed the log writes was swallowed');
});
