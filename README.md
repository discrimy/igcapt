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
privileges, which starts the app elevated at logon without a UAC prompt. A
legacy HKCU `Run` entry, if present, is migrated to the task automatically.

## Requirements

- Windows 10/11
- An administrator account (UAC)
- Go 1.20+ (any modern Go should work)

## Build

From repo root:

```bash
go mod tidy
go build -ldflags="-H=windowsgui" -o igcapt.exe .
```

> The `windowsgui` flag builds a background app (no console window).

## Install

1. Create a stable folder (recommended):

   * `Win + R` → `%LOCALAPPDATA%`
   * Create folder: `CapsLangSwitch` (or `igcapt`)
2. Copy `igcapt.exe` into that folder, e.g.:

   * `%LOCALAPPDATA%\CapsLangSwitch\igcapt.exe`
3. Run the app and approve the UAC prompt.
4. Right-click the tray icon → enable **Start with Windows**.

### Updating

Replace the `.exe` **in the same folder** (exit the running instance first).
If you moved the binary, toggle **Start with Windows** off and on again to refresh the stored path.

## Usage tips

* If language switching doesn’t work, try switching the mode in the tray menu:

  * `Alt + Shift` / `Ctrl + Shift` / `Win + Space`
* Caps Lock LED/state should **not** toggle when pressing Caps alone (that means the hook is active).
* Press **Shift + Caps** to toggle caps normally.
* In an elevated window the hotkey only works while this app is elevated.
