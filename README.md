# igcapt

Small Windows tray utility that repurposes **Caps Lock** to switch input language/layout.

## What it does

- **Caps Lock** (without Shift) → switches the current keyboard layout (default: **Alt + Shift**).
- **Shift + Caps Lock** → works as normal Caps Lock (toggles caps state).
- Runs in the background with a **tray icon**:
  - Enable/Disable hotkey handling
  - Choose switching mode: `Alt+Shift`, `Ctrl+Shift`, or `Win+Space`
  - Toggle **Start with Windows**
  - Exit

### Administrator rights

The utility runs elevated. Windows UIPI silently drops synthetic input sent from a
medium-integrity process to an elevated foreground window, so an unelevated
CapsLock switcher cannot change the layout in windows started as administrator
(for example, an administrator terminal). On launch the app asks for elevation
via UAC; if you decline, it keeps running but the hotkey will not work in
elevated windows.

### Start with Windows

Startup is registered as a **Task Scheduler** task running with highest
privileges, which starts the app elevated at logon without a UAC prompt.
The task has no time limit, so Windows won't stop igcapt after 72 hours.
On launch, igcapt migrates legacy HKCU `Run` entries and updates enabled
tasks that lack elevation or still have a time limit.

## Requirements

- Windows 10/11 (x64)
- An administrator account (UAC)

## Install

Download `igcapt-setup-<version>.exe` from
[Releases](https://github.com/discrimy/igcapt/releases) and run it. The installer:

- installs to `C:\Program Files\igcapt`;
- adds a Start Menu shortcut and an entry in **Apps & Features**;
- offers **Start igcapt with Windows** (creates the elevated logon task);
- removes a previous per-user install from `%LOCALAPPDATA%\igcapt`.

Uninstall through **Settings → Apps → Installed apps → igcapt**.
The portable `igcapt.exe` is attached to each release as well.

The installer is not code-signed; Windows SmartScreen may show a warning.

## Build

Requires Go 1.20+:

```powershell
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist\igcapt.exe .
```

### Build the installer and release locally

Requires [Inno Setup 6](https://jrsoftware.org/isinfo.php):

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1 -Version 1.1.2
gh release create v1.1.2 dist\igcapt.exe dist\igcapt-setup-1.1.2.exe `
  --title "igcapt v1.1.2" --generate-notes
```

There is no CI; releases are built and published from a local checkout.

## Usage tips

* If language switching doesn’t work, try switching the mode in the tray menu:

  * `Alt + Shift` / `Ctrl + Shift` / `Win + Space`
* Caps Lock LED/state should **not** toggle when pressing Caps alone (that means the hook is active).
* Press **Shift + Caps** to toggle caps normally.
* In an elevated window the hotkey only works while this app is elevated.
