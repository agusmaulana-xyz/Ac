//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// NewCallback allocates a process-lifetime Windows callback trampoline. Do not
// call it from the periodic chart monitor: the Windows callback table is
// finite, and MT5 chart enumeration runs every few seconds for each account.
var (
	windowEnumMu       sync.Mutex
	activeWindowEnum   atomic.Pointer[windowEnumHandler]
	windowEnumCallback = syscall.NewCallback(dispatchWindowEnum)
)

type windowEnumHandler struct {
	callback func(windows.HWND) uintptr
}

func dispatchWindowEnum(hwnd uintptr, _ uintptr) uintptr {
	handler := activeWindowEnum.Load()
	if handler == nil {
		return 1
	}
	return handler.callback(windows.HWND(hwnd))
}

func enumWindows(callback func(windows.HWND) uintptr) {
	windowEnumMu.Lock()
	defer windowEnumMu.Unlock()
	activeWindowEnum.Store(&windowEnumHandler{callback: callback})
	defer activeWindowEnum.Store(nil)
	_ = windows.EnumWindows(windowEnumCallback, nil)
}

func enumChildWindows(parent windows.HWND, callback func(windows.HWND) uintptr) {
	windowEnumMu.Lock()
	defer windowEnumMu.Unlock()
	activeWindowEnum.Store(&windowEnumHandler{callback: callback})
	defer activeWindowEnum.Store(nil)
	windows.EnumChildWindows(parent, windowEnumCallback, nil)
}

func manageMT5Charts(processID uint32, stopped <-chan struct{}, enforceSingle bool) {
	// Hide managed client MT5 terminals from the desktop & Windows taskbar so
	// they run silently in the background while keeping master/manual MT5 visible.
	for _, delay := range []time.Duration{1 * time.Second, 2 * time.Second, 2 * time.Second} {
		select {
		case <-stopped:
			return
		case <-time.After(delay):
		}
		hideMT5MainWindow(processID)
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stopped:
			return
		case <-ticker.C:
			hideMT5MainWindow(processID)
			if enforceSingle {
				enforceSingleMT5Chart(processID)
			}
		}
	}
}

func windowClassName(hwnd uintptr, user32 *windows.LazyDLL) string {
	var buf [128]uint16
	n, _, _ := user32.NewProc("GetClassNameW").Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// findMT5MainWindow locates a process's MT5 main window even when it is hidden
// (SW_HIDE), so WM_CLOSE and chart management keep working in background mode.
func findMT5MainWindow(processID uint32, user32 *windows.LazyDLL) windows.HWND {
	getWindowRect := user32.NewProc("GetWindowRect")
	getWindow := user32.NewProc("GetWindow")
	const gwOwner = 4
	var exact windows.HWND
	var fallback windows.HWND
	var largestArea int64
	enumWindows(func(hwnd windows.HWND) uintptr {
		var owner uint32
		windows.GetWindowThreadProcessId(hwnd, &owner)
		if owner != processID {
			return 1
		}
		cls := windowClassName(uintptr(hwnd), user32)
		if strings.HasPrefix(cls, "MetaQuotes::MetaTrader") {
			exact = hwnd
			return 0
		}
		parentOwner, _, _ := getWindow.Call(uintptr(hwnd), gwOwner)
		if parentOwner != 0 {
			return 1
		}
		if windowText(uintptr(hwnd), user32) == "" {
			return 1
		}
		var bounds struct{ Left, Top, Right, Bottom int32 }
		if result, _, _ := getWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&bounds))); result != 0 {
			area := int64(bounds.Right-bounds.Left) * int64(bounds.Bottom-bounds.Top)
			if area > largestArea {
				fallback = hwnd
				largestArea = area
			}
		}
		return 1
	})
	if exact != 0 {
		return exact
	}
	return fallback
}

// hideMT5MainWindow hides all visible top-level windows of a managed client
// MT5 process (removing it from the Windows taskbar) while keeping its message
// loop, charts, and Expert Advisors running normally.
func hideMT5MainWindow(processID uint32) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	showWindow := user32.NewProc("ShowWindowAsync")
	const swHide = uintptr(0)
	enumWindows(func(hwnd windows.HWND) uintptr {
		var owner uint32
		windows.GetWindowThreadProcessId(hwnd, &owner)
		if owner == processID && windows.IsWindowVisible(hwnd) {
			showWindow.Call(uintptr(hwnd), swHide)
		}
		return 1
	})
}

// requestMT5Close asks the terminal's main window to close normally (WM_CLOSE)
// so MT5 saves its state, including the Market Watch symbol list.
func requestMT5Close(processID uint32) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	postMessage := user32.NewProc("PostMessageW")
	if mainWindow := findMT5MainWindow(processID, user32); mainWindow != 0 {
		postMessage.Call(uintptr(mainWindow), 0x0010, 0, 0) // WM_CLOSE
	}
}

func enforceSingleMT5Chart(processID uint32) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	postMessage := user32.NewProc("PostMessageW")
	mainWindow := findMT5MainWindow(processID, user32)
	if mainWindow == 0 {
		return
	}
	kept := false
	enumChildWindows(mainWindow, func(hwnd windows.HWND) uintptr {
		if !isMT5ChartWindowTitle(windowText(uintptr(hwnd), user32)) {
			return 1
		}
		if !kept {
			kept = true
			return 1
		}
		postMessage.Call(uintptr(hwnd), 0x0010, 0, 0) // WM_CLOSE
		return 1
	})
}

func windowText(hwnd uintptr, user32 *windows.LazyDLL) string {
	length, _, _ := user32.NewProc("GetWindowTextLengthW").Call(hwnd)
	if length == 0 || length > 256 {
		return ""
	}
	buffer := make([]uint16, length+1)
	user32.NewProc("GetWindowTextW").Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return windows.UTF16ToString(buffer)
}

func isMT5ChartWindowTitle(title string) bool {
	title = strings.ToUpper(strings.TrimSpace(title))
	for _, period := range []string{",M1", ",M2", ",M3", ",M4", ",M5", ",M6", ",M10", ",M12", ",M15", ",M20", ",M30", ",H1", ",H2", ",H3", ",H4", ",H6", ",H8", ",H12", ",D1", ",W1", ",MN1"} {
		if strings.HasSuffix(title, period) {
			return true
		}
	}
	return false
}

func prepareChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x00000200, // CREATE_NEW_PROCESS_GROUP
	}
}

func stopChildProcess(cmd *exec.Cmd, done <-chan error, timeout time.Duration) error {
	select {
	case err := <-done:
		return err
	default:
	}
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	// CTRL_BREAK_EVENT gives the terminal a graceful stop before the supervisor
	// falls back to TerminateProcess.
	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid)); err != nil {
		_ = cmd.Process.Kill()
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		_ = cmd.Process.Kill()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			return os.ErrDeadlineExceeded
		}
	}
}
