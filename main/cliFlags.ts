// main/cliFlags.ts — `--help`, `-h` and `--version` on the app binary (#503): AIpermiler
// is a tray app, not a CLI, so they print a short text and exit before the app starts.
// Pure (no imports): argv in, action out. The printing and the exit are
// main/exitOnCliFlag.ts's. The text is English whatever the interface language: like
// the core's CLI (docs/CORE-CLI.md), it is read on a terminal.

export type CliAction = 'start' | 'help' | 'version';

/** The two actions that print. Every other switch goes to Electron and Chromium: the app starts. */
export type CliPrintAction = Exclude<CliAction, 'start'>;

const HELP_FLAGS: readonly string[] = ['--help', '-h'];
const VERSION_FLAGS: readonly string[] = ['--version'];
/** Chromium's switch terminator: what follows is a positional argument, never a switch. */
const SWITCH_TERMINATOR = '--';

/**
 * What the command line asks. argv[0] is the binary; in development the app folder
 * follows it (`electron . --help`), which is no flag and needs no special case. The
 * first known flag wins.
 */
export function cliAction(argv: readonly string[]): CliAction {
  for (const arg of argv.slice(1)) {
    if (arg === SWITCH_TERMINATOR) break;
    if (HELP_FLAGS.includes(arg)) return 'help';
    if (VERSION_FLAGS.includes(arg)) return 'version';
  }
  return 'start';
}

/** What `--help` and `--version` print: one screen at most. */
export function cliText(action: CliPrintAction, version: string): string {
  if (action === 'version') return `AIpermiler ${version}\n`;
  return [
    `AIpermiler ${version}`,
    '',
    'AIpermiler is a tray app, not a command-line tool. Started without the flags below,',
    'it opens its widget and its tray icon; accounts, notifications, updates and',
    'diagnostics live in its Settings.',
    '',
    "Quota and usage data on the terminal come from the core's CLI, for example:",
    '',
    '  aipermiler-core usage <provider> --json',
    '',
    'See docs/CORE-CLI.md: https://github.com/suppressio/aipermiler/blob/main/docs/CORE-CLI.md',
    'Every other flag goes to Electron and Chromium unchanged, and the app starts.',
    '',
    '  --help, -h     Print this text and exit',
    '  --version      Print the version and exit',
    '',
  ].join('\n');
}
