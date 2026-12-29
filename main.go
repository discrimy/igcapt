package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// Hook
	WH_KEYBOARD_LL = 13
	HC_ACTION      = 0
	LLKHF_INJECTED = 0x00000010

	WM_KEYDOWN    = 0x0100
	WM_KEYUP      = 0x0101
	WM_SYSKEYDOWN = 0x0104
	WM_SYSKEYUP   = 0x0105

	VK_CAPITAL = 0x14
	VK_SHIFT   = 0x10

	INPUT_KEYBOARD  = 1
	KEYEVENTF_KEYUP = 0x00000002

	VK_CONTROL = 0x11
	VK_MENU    = 0x12 // Alt
	VK_LWIN    = 0x5B
	VK_SPACE   = 0x20

	// Tray/window
	WM_APP      = 0x8000
	WM_TRAYICON = WM_APP + 1

	WM_COMMAND = 0x0111
	WM_DESTROY = 0x0002
	WM_CLOSE   = 0x0010
	WM_TIMER   = 0x0113

	TRAY_RETRY_TIMER_ID    = 1
	TRAY_RETRY_INTERVAL_MS = 1000

	// NotifyIcon
	NIM_ADD    = 0x00000000
	NIM_MODIFY = 0x00000001
	NIM_DELETE = 0x00000002

	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004

	// Mouse messages
	WM_RBUTTONUP = 0x0205
	WM_LBUTTONUP = 0x0202

	// Menus
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	MF_STRING    = 0x0000
	MF_CHECKED   = 0x0008
	MF_UNCHECKED = 0x0000
	MF_SEPARATOR = 0x0800
	MF_POPUP     = 0x0010

	IDI_APPLICATION = 32512
	IDC_ARROW       = 32512

	CW_USEDEFAULT = 0x80000000
	SW_SHOWNORMAL = 1
)

// Menu command IDs
const (
	CMD_TOGGLE_ENABLED = 1001
	CMD_MODE_CTRLSHIFT = 1101
	CMD_MODE_ALTSHIFT  = 1102
	CMD_MODE_WINSPACE  = 1103

	CMD_TOGGLE_STARTUP = 1150

	CMD_EXIT = 1201
)

const (
	taskName     = "igcapt"
	runValueName = "igcapt" // HKCU\...\Run value name
)

type SwitchMode int

const (
	ModeCtrlShift SwitchMode = iota
	ModeAltShift
	ModeWinSpace
)

type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type KEYBDINPUT struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

// On 64-bit Windows, INPUT must be 40 bytes.
// The union is 32 bytes; KEYBDINPUT is 24, so pad to 32.
type INPUT struct {
	Type uint32
	_    uint32 // alignment
	Ki   KEYBDINPUT
	_    [8]byte // pad union to 32 bytes (24 + 8)
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type MSG struct {
	Hwnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

type POINT struct {
	X int32
	Y int32
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             windows.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UTimeoutVersion  uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	procSendInput           = user32.NewProc("SendInput")

	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")

	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")

	procLoadIconW   = user32.NewProc("LoadIconW")
	procLoadCursorW = user32.NewProc("LoadCursorW")

	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenuW      = user32.NewProc("AppendMenuW")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procSetForegroundWnd = user32.NewProc("SetForegroundWindow")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procCheckMenuItem    = user32.NewProc("CheckMenuItem")
	procSetTimer         = user32.NewProc("SetTimer")
	procKillTimer        = user32.NewProc("KillTimer")

	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")

	procShell_NotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW     = shell32.NewProc("ShellExecuteW")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	procMessageBoxW = user32.NewProc("MessageBoxW")
)

var (
	hHook      windows.Handle
	hwnd       windows.Handle
	enabled    = true
	switchMode = ModeAltShift

	trayIconAdded     bool
	trayRetryActive   bool
	taskbarCreatedMsg uint32

	startWithWindows = false

	menuRoot windows.Handle
	menuMode windows.Handle
)

func wstr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func messageBox(title, text string) {
	procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(wstr(text))),
		uintptr(unsafe.Pointer(wstr(title))),
		0,
	)
}

func isShiftDown() bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(VK_SHIFT))
	return (r & 0x8000) != 0
}

func sendKeyCombo(down []uint16, up []uint16) {
	inputs := make([]INPUT, 0, len(down)+len(up))

	for _, vk := range down {
		inputs = append(inputs, INPUT{
			Type: INPUT_KEYBOARD,
			Ki: KEYBDINPUT{
				WVk:     vk,
				DwFlags: 0,
			},
		})
	}
	for _, vk := range up {
		inputs = append(inputs, INPUT{
			Type: INPUT_KEYBOARD,
			Ki: KEYBDINPUT{
				WVk:     vk,
				DwFlags: KEYEVENTF_KEYUP,
			},
		})
	}

	if len(inputs) == 0 {
		return
	}
	_, _, _ = procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
}

func triggerLanguageSwitch() {
	switch switchMode {
	case ModeCtrlShift:
		sendKeyCombo([]uint16{VK_CONTROL, VK_SHIFT}, []uint16{VK_SHIFT, VK_CONTROL})
	case ModeAltShift:
		sendKeyCombo([]uint16{VK_MENU, VK_SHIFT}, []uint16{VK_SHIFT, VK_MENU})
	case ModeWinSpace:
		sendKeyCombo([]uint16{VK_LWIN, VK_SPACE}, []uint16{VK_SPACE, VK_LWIN})
	default:
		sendKeyCombo([]uint16{VK_CONTROL, VK_SHIFT}, []uint16{VK_SHIFT, VK_CONTROL})
	}
}

func callNext(nCode int, wParam uintptr, lParam uintptr) uintptr {
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

var hookProc = syscall.NewCallback(func(nCode int, wParam uintptr, lParam uintptr) uintptr {
	if nCode == HC_ACTION {
		if !enabled {
			return callNext(nCode, wParam, lParam)
		}

		kb := (*KBDLLHOOKSTRUCT)(unsafe.Pointer(lParam))
		if (kb.Flags & LLKHF_INJECTED) != 0 {
			return callNext(nCode, wParam, lParam)
		}

		if kb.VkCode == VK_CAPITAL {
			// Shift+Caps => normal Caps Lock
			if isShiftDown() {
				return callNext(nCode, wParam, lParam)
			}

			// Caps alone => language switch, suppress Caps toggle
			if wParam == WM_KEYDOWN || wParam == WM_SYSKEYDOWN {
				triggerLanguageSwitch()
			}
			if wParam == WM_KEYDOWN || wParam == WM_SYSKEYDOWN || wParam == WM_KEYUP || wParam == WM_SYSKEYUP {
				return 1
			}
		}
	}
	return callNext(nCode, wParam, lParam)
})

func addTrayIcon() error {
	// Use default application icon
	hIcon, _, _ := procLoadIconW.Call(0, uintptr(IDI_APPLICATION))

	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	nid.UCallbackMessage = WM_TRAYICON
	nid.HIcon = windows.Handle(hIcon)
	copy(nid.SzTip[:], windows.StringToUTF16("Caps → Language switch\nShift+Caps → CapsLock"))

	r, _, err := procShell_NotifyIconW.Call(uintptr(NIM_ADD), uintptr(unsafe.Pointer(&nid)))
	if r == 0 {
		return err
	}
	return nil
}

// ensureTrayIcon adds the tray icon, or arms a timer to retry while the shell
// is not ready yet (Explorer/taskbar starts after the logon trigger fires).
func ensureTrayIcon() {
	if trayIconAdded {
		return
	}
	if err := addTrayIcon(); err != nil {
		if !trayRetryActive {
			r, _, _ := procSetTimer.Call(uintptr(hwnd), TRAY_RETRY_TIMER_ID, TRAY_RETRY_INTERVAL_MS, 0)
			trayRetryActive = r != 0
		}
		return
	}
	trayIconAdded = true
	stopTrayRetry()
}

func stopTrayRetry() {
	if trayRetryActive {
		_, _, _ = procKillTimer.Call(uintptr(hwnd), TRAY_RETRY_TIMER_ID)
		trayRetryActive = false
	}
}

func removeTrayIcon() {
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	_, _, _ = procShell_NotifyIconW.Call(uintptr(NIM_DELETE), uintptr(unsafe.Pointer(&nid)))
	trayIconAdded = false
}

// --------- Startup (elevated Task Scheduler task) ---------

func exePath() (string, error) { return os.Executable() }

func isElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// relaunchElevated starts a new instance of this executable via UAC.
// Returns true when the elevated instance was launched.
func relaunchElevated() bool {
	p, err := exePath()
	if err != nil {
		return false
	}
	verb := wstr("runas")
	file := wstr(p)
	r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		0,
		SW_SHOWNORMAL,
	)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(file)
	return r > 32
}

func schtasks(args ...string) (string, error) {
	cmd := exec.Command("schtasks.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func isTaskEnabled() bool {
	_, err := schtasks("/Query", "/TN", taskName)
	return err == nil
}

func taskNeedsMigration(definition string) bool {
	// schtasks omits the default 72-hour limit. Trigger limits are independent.
	_, settings, _ := strings.Cut(definition, "<Settings>")
	settings, _, _ = strings.Cut(settings, "</Settings>")
	return !strings.Contains(settings, "<Enabled>false</Enabled>") &&
		(!strings.Contains(definition, "<RunLevel>HighestAvailable</RunLevel>") ||
			!strings.Contains(settings, "<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>"))
}

// Keep the elevated task definition in memory. Pass paths as data, not script text.
const startupTaskScript = `
$ErrorActionPreference = 'Stop'
$scheduler = New-Object -ComObject Schedule.Service
$scheduler.Connect()
$folder = $scheduler.GetFolder('\')

function Get-StartupDefinition($existing) {
    if ($null -ne $existing) {
        if (!$existing.Settings.Enabled -or $existing.Actions.Count -ne 1 -or
            $existing.Actions.Item(1).Path.Trim('"') -ine $env:IGCAPT_EXE) { return }
        $task = $existing
    } else {
        $task = $scheduler.NewTask(0)
        $task.Principal.UserId = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $task.Principal.LogonType = 3 # Interactive token
        $null = $task.Triggers.Create(9) # Logon
        $task.Actions.Create(0).Path = $env:IGCAPT_EXE
    }
    $task.Principal.RunLevel = 1 # Highest available
    $task.Settings.ExecutionTimeLimit = 'PT0S'
    return $task
}
`

func registerTask(migrate bool) error {
	p, err := exePath()
	if err != nil {
		return err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	script := startupTaskScript
	if migrate {
		script += `$existing = $folder.GetTask('` + taskName + `').Definition`
	}
	script += `
$task = Get-StartupDefinition $existing
if ($null -ne $task) {
    $null = $folder.RegisterTaskDefinition('` + taskName + `', $task, 6, $null, $null, 3, $null)
}`
	cmd := exec.Command(system+`\WindowsPowerShell\v1.0\powershell.exe`, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "IGCAPT_EXE="+p)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return errors.Join(err, errors.New(strings.TrimSpace(string(out))))
	}
	return nil
}

func disableTask() error {
	out, err := schtasks("/Delete", "/TN", taskName, "/F")
	if err != nil {
		return errors.New(strings.TrimSpace(out))
	}
	return nil
}

func isRunKeyEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValueName)
	return err == nil
}

func disableRunKey() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		// If key cannot be opened, treat as already disabled
		return nil
	}
	defer k.Close()
	_ = k.DeleteValue(runValueName)
	return nil
}

func getStartupState() bool {
	return isTaskEnabled() || isRunKeyEnabled()
}

// Enables startup through an elevated scheduled task. HKCU Run is not used
// because a medium-integrity instance cannot inject the switch hotkey into
// elevated windows (UIPI drops SendInput).
func enableStartup() (method string, err error) {
	if err := registerTask(false); err != nil {
		return "", errors.New("Task Scheduler failed:\n" + err.Error())
	}
	_ = disableRunKey()
	return "Task Scheduler (highest privileges)", nil
}

func disableStartup() (method string, err error) {
	// Remove both to be safe
	var errs []string

	if isTaskEnabled() {
		if e := disableTask(); e != nil {
			errs = append(errs, "Task Scheduler:\n"+e.Error())
		} else {
			method = "Task Scheduler"
		}
	}
	if isRunKeyEnabled() {
		if e := disableRunKey(); e != nil {
			errs = append(errs, "HKCU Run:\n"+e.Error())
		} else if method == "" {
			method = "HKCU Run"
		} else {
			method = method + " + HKCU Run"
		}
	}

	if len(errs) > 0 {
		return method, errors.New(strings.Join(errs, "\n\n"))
	}
	if method == "" {
		method = "None"
	}
	return method, nil
}

// ---------------- Menus ----------------

func buildMenus() {
	// Root popup
	h, _, _ := procCreatePopupMenu.Call()
	menuRoot = windows.Handle(h)

	// Mode submenu
	h2, _, _ := procCreatePopupMenu.Call()
	menuMode = windows.Handle(h2)

	_ = appendMenu(menuMode, MF_STRING, CMD_MODE_CTRLSHIFT, "Ctrl + Shift")
	_ = appendMenu(menuMode, MF_STRING, CMD_MODE_ALTSHIFT, "Alt + Shift")
	_ = appendMenu(menuMode, MF_STRING, CMD_MODE_WINSPACE, "Win + Space")

	_ = appendMenu(menuRoot, MF_STRING, CMD_TOGGLE_ENABLED, "Enabled")
	_ = appendMenu(menuRoot, MF_SEPARATOR, 0, "")
	_ = appendMenuPopup(menuRoot, menuMode, "Mode")
	_ = appendMenu(menuRoot, MF_SEPARATOR, 0, "")
	_ = appendMenu(menuRoot, MF_STRING, CMD_TOGGLE_STARTUP, "Start with Windows")
	_ = appendMenu(menuRoot, MF_SEPARATOR, 0, "")
	_ = appendMenu(menuRoot, MF_STRING, CMD_EXIT, "Exit")

	updateMenuChecks()
}

func appendMenu(hMenu windows.Handle, flags uint32, id uint32, text string) error {
	var txt *uint16
	if text != "" {
		txt = wstr(text)
	}
	r, _, err := procAppendMenuW.Call(uintptr(hMenu), uintptr(flags), uintptr(id), uintptr(unsafe.Pointer(txt)))
	if r == 0 {
		return err
	}
	return nil
}

func appendMenuPopup(hMenu windows.Handle, hSub windows.Handle, text string) error {
	r, _, err := procAppendMenuW.Call(
		uintptr(hMenu),
		uintptr(MF_POPUP|MF_STRING),
		uintptr(hSub),
		uintptr(unsafe.Pointer(wstr(text))),
	)
	if r == 0 {
		return err
	}
	return nil
}

func checkMenuItem(hMenu windows.Handle, id uint32, checked bool) {
	state := uint32(MF_UNCHECKED)
	if checked {
		state = MF_CHECKED
	}
	_, _, _ = procCheckMenuItem.Call(uintptr(hMenu), uintptr(id), uintptr(state))
}

func updateMenuChecks() {
	checkMenuItem(menuRoot, CMD_TOGGLE_ENABLED, enabled)

	checkMenuItem(menuMode, CMD_MODE_CTRLSHIFT, switchMode == ModeCtrlShift)
	checkMenuItem(menuMode, CMD_MODE_ALTSHIFT, switchMode == ModeAltShift)
	checkMenuItem(menuMode, CMD_MODE_WINSPACE, switchMode == ModeWinSpace)

	checkMenuItem(menuRoot, CMD_TOGGLE_STARTUP, startWithWindows)
}

func showTrayMenu() {
	var pt POINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	// Required for TrackPopupMenu to work reliably with tray icons
	_, _, _ = procSetForegroundWnd.Call(uintptr(hwnd))

	cmd, _, _ := procTrackPopupMenu.Call(
		uintptr(menuRoot),
		uintptr(TPM_RIGHTBUTTON|TPM_RETURNCMD),
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(hwnd),
		0,
	)
	if cmd != 0 {
		handleCommand(uint32(cmd))
	}
}

func handleCommand(cmd uint32) {
	switch cmd {
	case CMD_TOGGLE_ENABLED:
		enabled = !enabled
		updateMenuChecks()

	case CMD_MODE_CTRLSHIFT:
		switchMode = ModeCtrlShift
		updateMenuChecks()
	case CMD_MODE_ALTSHIFT:
		switchMode = ModeAltShift
		updateMenuChecks()
	case CMD_MODE_WINSPACE:
		switchMode = ModeWinSpace
		updateMenuChecks()

	case CMD_TOGGLE_STARTUP:
		if startWithWindows {
			method, err := disableStartup()
			if err != nil {
				messageBox("igcapt - Disable startup failed", err.Error())
			} else {
				_ = method
			}
		} else {
			method, err := enableStartup()
			if err != nil {
				messageBox("igcapt - Enable startup failed", err.Error())
			} else {
				// Optional: show which method was used
				_ = method
			}
		}
		startWithWindows = getStartupState()
		updateMenuChecks()

	case CMD_EXIT:
		_, _, _ = procDestroyWindow.Call(uintptr(hwnd))
	}
}

var wndProc = syscall.NewCallback(func(hWnd uintptr, msg uint32, wParam uintptr, lParam uintptr) uintptr {
	switch msg {
	case taskbarCreatedMsg:
		// Explorer restarted: re-add the icon once the new taskbar is up.
		trayIconAdded = false
		ensureTrayIcon()
		return 0

	case WM_TIMER:
		if uint32(wParam) == TRAY_RETRY_TIMER_ID {
			ensureTrayIcon()
			return 0
		}

	case WM_TRAYICON:
		// Left click: toggle enabled. Right click: menu.
		switch uint32(lParam) {
		case WM_LBUTTONUP:
			enabled = !enabled
			updateMenuChecks()
			return 0
		case WM_RBUTTONUP:
			showTrayMenu()
			return 0
		}
		return 0

	case WM_COMMAND:
		handleCommand(uint32(wParam & 0xffff))
		return 0

	case WM_CLOSE:
		_, _, _ = procDestroyWindow.Call(hWnd)
		return 0

	case WM_DESTROY:
		stopTrayRetry()
		removeTrayIcon()
		if hHook != 0 {
			_, _, _ = procUnhookWindowsHookEx.Call(uintptr(hHook))
		}
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hWnd, uintptr(msg), wParam, lParam)
	return ret
})

func createHiddenWindow() error {
	hMod, _, _ := procGetModuleHandleW.Call(0)
	className := wstr("igcaptTrayClass")

	// Register window class
	hCursor, _, _ := procLoadCursorW.Call(0, uintptr(IDC_ARROW))
	hIcon, _, _ := procLoadIconW.Call(0, uintptr(IDI_APPLICATION))

	var wc WNDCLASSEXW
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	wc.LpfnWndProc = wndProc
	wc.HInstance = windows.Handle(hMod)
	wc.HCursor = windows.Handle(hCursor)
	wc.HIcon = windows.Handle(hIcon)
	wc.HIconSm = windows.Handle(hIcon)
	wc.LpszClassName = className

	r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if r == 0 {
		_ = err
	}

	// Create an invisible window
	h, _, err2 := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(wstr("igcapt"))),
		0,
		uintptr(CW_USEDEFAULT), uintptr(CW_USEDEFAULT),
		uintptr(CW_USEDEFAULT), uintptr(CW_USEDEFAULT),
		0, 0,
		hMod,
		0,
	)
	if h == 0 {
		return err2
	}

	hwnd = windows.Handle(h)
	return nil
}

func installHook() error {
	hMod, _, _ := procGetModuleHandleW.Call(0)
	r, _, err := procSetWindowsHookExW.Call(
		uintptr(WH_KEYBOARD_LL),
		hookProc,
		hMod,
		0,
	)
	if r == 0 {
		return err
	}
	hHook = windows.Handle(r)
	return nil
}

func messageLoop() {
	var msg MSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 { // 0=WM_QUIT, -1=error
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--register-startup" {
		if !isElevated() || registerTask(false) != nil {
			os.Exit(1)
		}
		return
	}

	runtime.LockOSThread()

	if !isElevated() {
		if relaunchElevated() {
			return
		}
		messageBox("igcapt",
			"Administrator rights are required to switch the layout in elevated windows "+
				"(for example, a terminal started as administrator).\n\n"+
				"Continuing without elevation: Caps Lock will not switch the language there.")
	}

	if isElevated() {
		if isRunKeyEnabled() {
			if registerTask(false) == nil {
				_ = disableRunKey()
			}
		} else if definition, err := schtasks("/Query", "/TN", taskName, "/XML"); err == nil && taskNeedsMigration(definition) {
			_ = registerTask(true)
		}
	}

	// Detect startup state before menu checks
	startWithWindows = getStartupState()

	if err := createHiddenWindow(); err != nil {
		panic(err)
	}
	buildMenus()

	// Install the hook before the tray icon so Caps Lock works as soon as the
	// desktop is available, even while Explorer is still starting.
	if err := installHook(); err != nil {
		panic(err)
	}

	msgID, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(wstr("TaskbarCreated"))))
	taskbarCreatedMsg = uint32(msgID)
	ensureTrayIcon()

	messageLoop()
}
