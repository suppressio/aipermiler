🌐 **English** | [Italiano](INSTALLATION.it.md)

# Installing AIpermiler

> User guide, current: every installation path per system, the core alone, uninstalling, upgrading from older versions and where your data is. The short path is in the [README](../README.md); connecting your accounts is in its *First start*.

AIpermiler has two parts:

- **the core** (`aipermiler-core`): a background service that reads your accounts, keeps the history and computes the pace. It starts when you log in, for your user only;
- **the app**: the widget, the tray icon and Settings. It shows what the core computes.

Every package below installs both, unless it says *core alone*. Download the files from the **[latest release](https://github.com/suppressio/aipermiler/releases/latest)**, under *Assets*; pre-releases are on the [Releases](https://github.com/suppressio/aipermiler/releases) page.

| System | File |
|---|---|
| Windows | `AIpermiler-Setup-<version>.exe` |
| macOS, Apple Silicon only | `AIpermiler-<version>-arm64.pkg` |
| Debian, Ubuntu | `aipermiler_<version>_amd64.deb` |
| Linux, any distribution | `AIpermiler-<version>.AppImage` |
| Debian, Ubuntu, core alone | `aipermiler-core-<version>-linux-amd64.deb` |
| Linux, core alone, other distributions | `aipermiler-core-<version>-linux-x64.tar.gz` |

The packages are not signed: Windows SmartScreen and macOS Gatekeeper warn the first time.

## Windows

### Install

1. Run `AIpermiler-Setup-<version>.exe`. If SmartScreen stops it, choose *More info* → *Run anyway*.
2. Choose the components:
   - **AIpermiler core**: always installed;
   - **App**: untick it for the core alone;
   - **Command line**: puts `aipermiler-core` in your `PATH`.
3. Finish the installer. It needs no administrator rights: everything goes under your user (`%LOCALAPPDATA%\Programs`).

**Check:** AIpermiler opens; in Settings → Service the service is running.

**Update:** run the new installer. It starts from the components you chose last time; an installed component you untick is removed.

**Coming from 0.6.x:** run the new installer over it. The old app and its service are replaced.

**Scripted install:** `AIpermiler-Setup-<version>.exe /S`, with `--no-app` for the core alone or `--no-path` without the command line. Without these options an update keeps the components already chosen.

### Uninstall

1. Settings → Apps → AIpermiler → *Uninstall*.
2. Untick the core to remove only the app and keep the service running. Removing the core removes the app too.

Scripted: the uninstaller takes `/S`, and `/S --keep-core` to remove only the app. Your data stays in both cases (see [Where your data is](#where-your-data-is)).

## macOS (Apple Silicon)

There is no package for Intel Macs. Tried on an Apple Silicon Mac with macOS 26.

### Install

1. Open `AIpermiler-<version>-arm64.pkg`.
2. If macOS blocks it (the package is not signed): System Settings → Privacy & Security → *Open Anyway*. On macOS 26 the warning may offer only *Move to Trash* and *Done*: choose *Done* and install from Terminal instead, in step 4.
3. In the installer, untick the app for the core alone. It asks for your administrator password, since it writes to `/usr/local/bin` and Applications.
4. Only if step 2 offered no *Open Anyway*, in Terminal:

   ```bash
   sudo installer -pkg ~/Downloads/AIpermiler-<version>-arm64.pkg -target /
   ```

   It asks for your password and ends with `The install was successful.` Gatekeeper checks what you open from Finder, not `installer`.

The core goes to `/usr/local/bin/aipermiler-core` and starts when you log in; the app goes to Applications and opens without further warnings.

**Check:** in Terminal, `aipermiler-core service status` prints a line with `installed` and `running`.

**Coming from 0.6.x:** run the installer. The app is replaced, and its service with it.

### Uninstall

1. Move AIpermiler from Applications to the Trash: the core and your data stay.
2. To remove the core too, in Terminal:

   ```bash
   aipermiler-core service uninstall
   sudo rm /usr/local/bin/aipermiler-core
   ```

## Linux

### Debian and Ubuntu

1. From the folder you downloaded it to:

   ```bash
   sudo apt install ./aipermiler_*.deb
   ```

2. Installed with `sudo` (or a `pkexec` prompt), it starts the service for the user who installs it, and at each of that user's logins. A software center may install it without saying who you are: then turn the service on from Settings → Service.
3. Another user of the same computer turns the service on with `aipermiler-core service install`, or from Settings → Service.

**Check:** `aipermiler-core service status` prints a line with `installed` and `running`. The `aipermiler` command opens the app.

**Updates** restart the service. **Coming from 0.6.7 or 0.6.8:** the new file replaces the old packages (two on 0.6.8, the app and the core) and registers the service for you; another user of the same computer who had it turns it on again from Settings → Service.

**Uninstall:** `sudo apt remove aipermiler` stops the service; your data stays.

### AppImage (any distribution)

1. Make it executable and run it:

   ```bash
   chmod +x AIpermiler-*.AppImage
   ./AIpermiler-*.AppImage
   ```

2. The AppImage has its own core and runs the service only while the app is open: Settings → Service → *Start*. It cannot install the service at login, since it runs from a temporary folder: for that, use the `.deb` or the core archive.

### Tray icon on GNOME

GNOME shows tray icons only with the AppIndicator extension. Without it AIpermiler has no icon, so there is no tray menu to open the widget again or to quit. On Debian:

1. Install the extension, then log out and in again:

   ```bash
   sudo apt install gnome-shell-extension-appindicator
   ```

2. Turn it on:

   ```bash
   gnome-extensions enable ubuntu-appindicators@ubuntu.com
   ```

**Check:** the AIpermiler icon is in the top bar while the app runs.

### Core alone (a server, no app)

- **Debian, Ubuntu:** `sudo apt install ./aipermiler-core-*.deb`. Installing the complete `.deb` over it replaces it; to go back to the core alone, remove `aipermiler` first.
- **Other distributions:** unpack `aipermiler-core-<version>-linux-x64.tar.gz` and follow its `INSTALL.txt`.

**Check:** `aipermiler-core service status`, as above.

## Updates

The app checks for new versions at startup and every 24 hours. When one is out it shows a notification that opens the right download in your browser; install it as above, over the old version.

## Upgrading from older versions

- **From v0.6.x to v0.7.0 or later:** the core keeps settings and history in its own store. Run the [migration script](UPGRADE-TO-0.7.md) once and they come back; the app's old file is never changed.
- **From IA Hypermiler (v0.4.x):** the app was renamed to AIpermiler in v0.5.0. Versions up to 0.4.18 announce the update but cannot open its download: get v0.5.0 from the [Releases](https://github.com/suppressio/aipermiler/releases) page, start it once (it moves settings, accounts and history over), then update. Already on v0.6.0 or later and your accounts are gone? Run the [migration script for v0.4.x](UPGRADE-FROM-0.4.md).

## Where your data is

| System | Core (settings, accounts, history) | App (window and display settings) |
|---|---|---|
| Windows | `%APPDATA%\aipermiler\store.json` | `%APPDATA%\AIpermiler\` |
| macOS | `~/Library/Application Support/aipermiler/store.json` | `~/Library/Application Support/AIpermiler/` |
| Linux | `~/.config/aipermiler/store.json` | `~/.config/AIpermiler/` |

Next to `store.json`, the `pacing-log` folder keeps every usage read of the last 90 days (the history retention), to tune the pace warnings. It stays on this computer and can be deleted.

On Linux, `~/.config` is `$XDG_CONFIG_HOME` when that is set. The Copilot token and the GLM key are not in these files: they are in the system keyring.
