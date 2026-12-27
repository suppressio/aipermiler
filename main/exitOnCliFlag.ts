// main/exitOnCliFlag.ts — prints and exits when the app binary was started with
// `--help`, `-h` or `--version` (#503). It acts at import, and main.ts imports it before
// anything else: the other imports of the entry act as they load (store/index.ts opens
// the settings file and may rewrite it), and none of that may happen for a `--help`.
// Not imported by the tests, which run in plain Node: exitOnCliFlag.test.ts loads the
// built file with a fake electron, fs and process; the decisions are in cliFlags.ts.

import { app } from 'electron';
import { writeSync } from 'node:fs';
import { cliAction, cliText } from './cliFlags';

const action = cliAction(process.argv);
if (action !== 'start') exitWith(cliText(action, app.getVersion()));

function exitWith(text: string): never {
  try {
    // Synchronous, so the text is out before the process ends: process.stdout is not
    // on every platform and kind of output.
    writeSync(1, text);
  } catch {
    // No stdout (started from a launcher): nothing to print to, exit all the same.
  }
  process.exit(0);
}
