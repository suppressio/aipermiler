🌐 **English** | [Italiano](README.it.md)

# AIpermiler

A small always-on-top widget for Windows, macOS and Linux that shows how fast you are using your **Claude**, **GitHub Copilot**, **Codex** (ChatGPT subscription), **GLM** (z.ai GLM Coding Plan) and **Mistral** (Pro plan) quotas, and how much you can still use today so each quota lasts until it renews.

A background service on your computer reads each quota, keeps the history and works out your pace on your working days; the widget, the tray icon and the notifications show the result.

> **Claude quotas need Claude Code.** Anthropic does not allow third-party apps to sign in to claude.ai or to store its session ([Claude Code legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)). The app reads the Claude quotas through [Claude Code](https://code.claude.com/docs/en/setup) installed and signed in on this computer, with your own sign-in.

<p align="center"><img src="docs/screenshots/widget-en.png" alt="The AIpermiler widget with example data" width="406"></p>

<sub>Example data, not a real account.</sub>

- **Claude, Copilot, Codex, GLM and Mistral** in one widget, each with its own quotas.
- **Your working days**: each account can follow its own schedule (full, half or day off per day of the week), so weekends do not count as time you could have spent the quota.
- **A budget for today**, recomputed every morning from what is left.
- **Notifications** when at the current pace a limit runs out before its reset, when it is almost used up, when today's use goes well over today's budget, and when a good part of a weekly or monthly limit would go unused.
- English and Italian interface.

> Personal project in active development (`v0.x-beta`). What is planned and in progress: [roadmap](https://github.com/users/suppressio/projects/5).

---

## Install

Download the file for your system from the **[latest release](https://github.com/suppressio/aipermiler/releases/latest)**, under *Assets*. The packages are not signed, so the system warns the first time.

**Windows:** run `AIpermiler-Setup-<version>.exe` (SmartScreen: *More info* → *Run anyway*) and keep the default components. No administrator rights needed.

**macOS (Apple Silicon only):** open `AIpermiler-<version>-arm64.pkg`. If macOS blocks it, System Settings → Privacy & Security → *Open Anyway*; on macOS 26, where that may be missing, install from Terminal:

```bash
sudo installer -pkg ~/Downloads/AIpermiler-<version>-arm64.pkg -target /
```

**Debian, Ubuntu:** from the folder you downloaded it to:

```bash
sudo apt install ./aipermiler_*.deb
```

**Other Linux distributions:** make `AIpermiler-<version>.AppImage` executable (`chmod +x`) and run it. The AppImage runs the background service only while the app is open.

**Check:** AIpermiler opens, and Settings → Service says the service is running.

**Coming from v0.6.x?** Run the [migration script](docs/UPGRADE-TO-0.7.md) once to bring back your settings and history.

The core alone (for a server), uninstalling, scripted installs, upgrades from older versions and where your data is: [docs/INSTALLATION.md](docs/INSTALLATION.md).

## First start

Open **Settings** (⚙ in the widget, or from the tray icon) → **Add account**, and choose the provider.

### Claude

1. Install [Claude Code](https://code.claude.com/docs/en/setup) and sign in with your Claude subscription (run `claude` once).
2. Add a Claude account. No login window: the app reads the 5-hour and 7-day limits through your Claude Code sign-in and stores no claude.ai session.

Each read opens a short Claude Code session that only asks for `/usage` (no model request, so it uses none of your quota): every 30 minutes by default, every 5 minutes while your usage is rising. If Claude Code is installed somewhere unusual, set its path in the account (*Claude Code binary*). Only one Claude account can be active, since there is one Claude Code sign-in per computer.

### Codex (ChatGPT)

1. Sign in to Codex on this computer: the [Codex CLI](https://developers.openai.com/codex/cli) (`codex login`) or the Codex extension of VS Code.
2. Add a Codex account. No login window: the app reads the usage through your Codex sign-in and stores no ChatGPT session.

If Codex is installed somewhere unusual, set its path in the account (*Codex binary*). Only one Codex account can be active, since there is one Codex sign-in per computer.

### GitHub Copilot

1. For a company seat on a `<name>.ghe.com` tenant, set the *GitHub domain* first.
2. Paste a Personal Access Token (fine-grained with *Plan* read-only, or classic with no scope) and *Save token*, or sign in with a GitHub OAuth App.

The token is kept in your system keyring (Windows Credential Manager, macOS Keychain, GNOME Keyring or KWallet), not in the app's files. Connecting and disconnecting go through the background service: while it is not running these buttons are disabled.

### GLM (z.ai)

1. In the z.ai console, API Keys → create a key of type *Personal Coding Plan* (a Standard key does not read the plan).
2. Paste it in the account and *Save API key*. The service checks it with one read and keeps it in the system keyring.

### Mistral

1. In the Mistral console, API keys → create a key.
2. Paste it in the account and *Save API key*. The service checks it with the billing reads and keeps it in the system keyring.

A Pro plan has two separate monthly allowances, **API** (the API and the coding tools) and **Vibe** (the Mistral Vibe client), plus a weekly Vibe limit: the widget shows them as separate windows, so you can see which one is consuming faster. Mistral's Billing API is **Beta**: its shape can change, the confirmed scope of this integration is personal/internal evaluation, and public distribution of the app with it stays out of scope until Mistral clarifies the Beta terms.

**Check:** the account's tab in the widget shows its quotas. If something is missing (signed out, Claude Code not installed, a wrong key), the account says what and what to do.

Optional, per account: the **work schedule** (last section of the account) and, only when the provider does not report it, the **renewal day**.

How to read every value of the widget, the tray icon, the settings and the notifications: [docs/USAGE.md](docs/USAGE.md).

## Privacy and security

What runs and what talks to whom:

- **On your computer**: the AIpermiler service and the app. They talk to each other only on `127.0.0.1`, with a token generated at every start of the service.
- **Claude**: the service runs your own Claude Code, which talks to Anthropic with your sign-in. The app stores no claude.ai session; those saved by earlier versions are deleted at the first start.
- **Codex**: the service runs your own `codex app-server`, which talks to ChatGPT with your sign-in. The app stores nothing of it; the chatgpt.com cookies of the old Codex login are deleted at the first start.
- **Copilot**: the service calls the GitHub API of your account's domain (github.com or your `.ghe.com` tenant) with your token.
- **GLM**: the service calls z.ai's usage API with your key.
- **Mistral**: the service calls Mistral's Billing API (`api.mistral.ai`) with your key.
- **Updates**: the app reads the list of GitHub Releases of this project.

Nothing else is sent anywhere. The Copilot token and the GLM and Mistral keys stay in the system keyring and are never shown in the interface or written to logs.

- **Format changes**: if a provider changes its response format, a pre-filled GitHub issue draft opens in your browser with the structure only (field names and types, never values); you decide whether to submit it. You can turn this off in Settings → Diagnostics.
- **Reporting a problem**: Settings → Diagnostics → *Create diagnostic report (GitHub)* saves a text file in Downloads and opens an issue draft. The file **does** contain your usage values (percentages, amounts, reset dates) but no names, ids or credentials. Issues on this repository are **public**: read the file before attaching it, or describe the problem without it.
- Codex is read through `codex app-server`, which Codex marks as experimental; GLM through z.ai's usage endpoint, the one z.ai's own plugin reads, which is not in its API reference; Mistral through its Billing API, which Mistral marks as Beta. Any of them may change.

## Development

Building from source, tests, packaging and the project structure: [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

## License

[MIT](LICENSE) © 2026 Daniele 'suppressio'.
