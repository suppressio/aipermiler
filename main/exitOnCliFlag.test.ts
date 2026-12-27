// main/exitOnCliFlag.test.ts — the module decides at import (#503): with --help, -h or
// --version it writes the text to stdout and exits 0; otherwise it does nothing. It is
// loaded in a fresh context with a fake electron, fs and process, as tray.test.ts does
// with the tray: the real module would write to this test's stdout and end the runner.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { Script } from 'node:vm';
import { createRequire } from 'node:module';

const filename = path.join(__dirname, 'exitOnCliFlag.js');
const source = new Script(fs.readFileSync(filename, 'utf8'), { filename });
// Compiled test: dist/main/ → project root two levels up.
const ROOT = path.join(__dirname, '..', '..');
const realRequire = createRequire(filename);

const stopped = new Error('process.exit');

/** What the module did when loaded with this argv: stdout, the exit code (null: it went on), the modules it required. */
function load(argv: string[], options: { stdoutFails?: boolean } = {}): { written: string[]; exitCode: number | null; required: string[] } {
  const written: string[] = [];
  const required: string[] = [];
  let exitCode: number | null = null;
  try {
    source.runInNewContext({
      exports: {},
      require: (name: string): unknown => {
        required.push(name);
        if (name === 'electron') return { app: { getVersion: (): string => '1.2.3-beta' } };
        if (name === 'node:fs') {
          return {
            writeSync: (fd: number, text: string): number => {
              assert.equal(fd, 1);
              if (options.stdoutFails) throw new Error('EBADF');
              written.push(text);
              return text.length;
            },
          };
        }
        return realRequire(name);
      },
      process: {
        argv,
        exit: (code: number): never => { exitCode = code; throw stopped; },
      },
    });
  } catch (err) {
    if (err !== stopped) throw err;
  }
  return { written, exitCode, required };
}

test('--help, -h and --version write to stdout and exit 0 at import', () => {
  const VERSION = 'AIpermiler 1.2.3-beta\n';
  const HELP_HEAD = 'AIpermiler 1.2.3-beta\n\n';
  for (const [argv, head] of [
    [['/usr/bin/aipermiler', '--help'], HELP_HEAD],
    [['/usr/bin/aipermiler', '-h'], HELP_HEAD],
    [['/usr/bin/aipermiler', '--version'], VERSION],
    [['/opt/electron/electron', '.', '--help'], HELP_HEAD],
  ] as const) {
    const { written, exitCode } = load([...argv]);
    assert.equal(exitCode, 0, argv.join(' '));
    assert.equal(written.length, 1, argv.join(' '));
    assert.ok(written[0]?.startsWith(head), written[0]);
  }
  assert.deepEqual(load(['/opt/electron/electron', '.', '--version']).written, [VERSION]);
});

test('without a known flag nothing is written and nothing exits', () => {
  for (const argv of [['/usr/bin/aipermiler'], ['/opt/electron/electron', '.'], ['/usr/bin/aipermiler', '--no-sandbox']]) {
    const { written, exitCode } = load(argv);
    assert.equal(exitCode, null, argv.join(' '));
    assert.deepEqual(written, [], argv.join(' '));
  }
});

test('without a stdout to write to (started from a launcher) it exits 0 all the same', () => {
  const { exitCode } = load(['/usr/bin/aipermiler', '--version'], { stdoutFails: true });
  assert.equal(exitCode, 0);
});

test('it requires electron, node:fs and its own decisions only: nothing of the app', () => {
  const { required } = load(['/usr/bin/aipermiler', '--version']);
  assert.deepEqual(new Set(required), new Set(['electron', 'node:fs', './cliFlags']));
});

test('main.ts imports it before everything else: the other imports of the entry act as they load', () => {
  const main = fs.readFileSync(path.join(ROOT, 'main.ts'), 'utf8')
    .replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');
  const firstImport = /^import\s+(?:[^'"]*?\sfrom\s+)?['"]([^'"]+)['"]/m.exec(main);
  assert.equal(firstImport?.[1], './main/exitOnCliFlag');
});
