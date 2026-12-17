//go:build windows

package platform

import (
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	wmNull          = 0x0000
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B
	wmApp           = 0x8000
	wmTrayCallback  = wmApp + 1

	mfString    = 0x0000
	mfSeparator = 0x0800

	tpmRightButton = 0x0002
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	idiApplication = 32512

	menuCmdShow         = 1001
	menuCmdNewNote      = 1002
	menuCmdOpenInbox    = 1003
	menuCmdBackupNow    = 1004
	menuCmdHide         = 1005
	menuCmdQuit         = 1006
	menuCmdShortcutBase = 2000
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandleW     = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procRegisterWindowMsgW   = user32.NewProc("RegisterWindowMessageW")
	procLoadIconW            = user32.NewProc("LoadIconW")
	procDestroyIcon          = user32.NewProc("DestroyIcon")
	procCreatePopupMenu      = user32.NewProc("CreatePopupMenu")
	procAppendMenuW          = user32.NewProc("AppendMenuW")
	procSetMenuDefaultItem   = user32.NewProc("SetMenuDefaultItem")
	procGetCursorPos         = user32.NewProc("GetCursorPos")
	procTrackPopupMenu       = user32.NewProc("TrackPopupMenu")
	procDestroyMenu          = user32.NewProc("DestroyMenu")
	procShellNotifyIconW     = shell32.NewProc("Shell_NotifyIconW")
	procExtractIconExW       = shell32.NewProc("ExtractIconExW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type TrayShortcutItem struct {
	ID   int64
	Name string
}

type TrayCallbacks struct {
	OnToggle      func()
	OnShow        func()
	OnNewNote     func()
	OnOpenInbox   func()
	OnBackupNow   func()
	OnHide        func()
	OnQuit        func()
	GetShortcuts  func() []TrayShortcutItem
	OnRunShortcut func(id int64)
}

type TrayIcon struct {
	mu               sync.Mutex
	hwnd             uintptr
	hIcon            uintptr
	ownedIcon        bool
	tooltip          string
	callbacks        TrayCallbacks
	taskbarCreatedId uint32
	readyCh          chan struct{}
	doneCh           chan struct{}
	stopped          bool
}

var (
	trayRegistryMu sync.RWMutex
	trayRegistry   = map[uintptr]*TrayIcon{}
	trayClassOnce  sync.Once
	trayClassName  = "VeltTrayWindowClass"
	trayWndProcCB  = syscall.NewCallback(trayWndProc)
)

func StartTray(tooltip string, cb TrayCallbacks) *TrayIcon {
	t := &TrayIcon{
		tooltip:   tooltip,
		callbacks: cb,
		readyCh:   make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	go t.run()
	return t
}

func (t *TrayIcon) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.doneCh)

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	classNamePtr, err := syscall.UTF16PtrFromString(trayClassName)
	if err != nil {
		close(t.readyCh)
		return
	}

	trayClassOnce.Do(func() {
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   trayWndProcCB,
			hInstance:     hInstance,
			lpszClassName: classNamePtr,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})

	if msgPtr, err := syscall.UTF16PtrFromString("TaskbarCreated"); err == nil {
		id, _, _ := procRegisterWindowMsgW.Call(uintptr(unsafe.Pointer(msgPtr)))
		t.taskbarCreatedId = uint32(id)
	}

	titlePtr, _ := syscall.UTF16PtrFromString("VeltTray")
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classNamePtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		0,
		0, 0, 0, 0,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		close(t.readyCh)
		return
	}

	t.mu.Lock()
	t.hwnd = hwnd
	t.hIcon, t.ownedIcon = loadAppTrayIcon()
	t.mu.Unlock()

	trayRegistryMu.Lock()
	trayRegistry[hwnd] = t
	trayRegistryMu.Unlock()

	t.addIcon()
	close(t.readyCh)

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	t.removeIcon()
	trayRegistryMu.Lock()
	delete(trayRegistry, hwnd)
	trayRegistryMu.Unlock()

	t.mu.Lock()
	if t.ownedIcon && t.hIcon != 0 {
		procDestroyIcon.Call(t.hIcon)
		t.hIcon = 0
		t.ownedIcon = false
	}
	t.hwnd = 0
	t.mu.Unlock()
}

func loadAppTrayIcon() (uintptr, bool) {
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		if pathPtr, err := syscall.UTF16PtrFromString(exePath); err == nil {
			var smallIcon uintptr
			count, _, _ := procExtractIconExW.Call(
				uintptr(unsafe.Pointer(pathPtr)),
				0,
				0,
				uintptr(unsafe.Pointer(&smallIcon)),
				1,
			)
			if count > 0 && smallIcon != 0 {
				return smallIcon, true
			}
		}
	}
	fallback, _, _ := procLoadIconW.Call(0, idiApplication)
	return fallback, false
}

func (t *TrayIcon) buildNID() notifyIconDataW {
	nid := notifyIconDataW{
		cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:             t.hwnd,
		uID:              1,
		uFlags:           nifMessage | nifIcon | nifTip,
		uCallbackMessage: wmTrayCallback,
		hIcon:            t.hIcon,
	}
	if tipUTF16, err := syscall.UTF16FromString(t.tooltip); err == nil {
		copy(nid.szTip[:len(nid.szTip)-1], tipUTF16)
	}
	return nid
}

func (t *TrayIcon) addIcon() {
	if t.hwnd == 0 {
		return
	}
	nid := t.buildNID()
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (t *TrayIcon) removeIcon() {
	if t.hwnd == 0 {
		return
	}
	nid := notifyIconDataW{
		cbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:   t.hwnd,
		uID:    1,
	}
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (t *TrayIcon) showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	appendMenuItem(hMenu, mfString, menuCmdShow, "Mostrar Velt")
	appendMenuItem(hMenu, mfString, menuCmdNewNote, "Nueva nota rápida")
	appendMenuItem(hMenu, mfString, menuCmdOpenInbox, "Abrir carpeta Inbox")
	appendMenuItem(hMenu, mfString, menuCmdBackupNow, "Respaldar notas ahora")

	var shortcuts []TrayShortcutItem
	if t.callbacks.GetShortcuts != nil {
		shortcuts = t.callbacks.GetShortcuts()
		if len(shortcuts) > 5 {
			shortcuts = shortcuts[:5]
		}
	}
	if len(shortcuts) > 0 {
		appendMenuItem(hMenu, mfSeparator, 0, "")
		for i, sc := range shortcuts {
			label := sc.Name
			if len(label) > 36 {
				label = label[:33] + "..."
			}
			appendMenuItem(hMenu, mfString, uintptr(menuCmdShortcutBase+i), "▶ "+label)
		}
	}

	appendMenuItem(hMenu, mfSeparator, 0, "")
	appendMenuItem(hMenu, mfString, menuCmdHide, "Ocultar ventana")
	appendMenuItem(hMenu, mfString, menuCmdQuit, "Salir")
	procSetMenuDefaultItem.Call(hMenu, menuCmdShow, 0)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmReturnCmd|tpmNoNotify|tpmRightButton,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		hwnd,
		0,
	)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	if cmd >= menuCmdShortcutBase && int(cmd-menuCmdShortcutBase) < len(shortcuts) {
		scID := shortcuts[int(cmd-menuCmdShortcutBase)].ID
		if t.callbacks.OnRunShortcut != nil {
			go t.callbacks.OnRunShortcut(scID)
		}
		return
	}

	switch cmd {
	case menuCmdShow:
		if t.callbacks.OnShow != nil {
			go t.callbacks.OnShow()
		}
	case menuCmdNewNote:
		if t.callbacks.OnNewNote != nil {
			go t.callbacks.OnNewNote()
		}
	case menuCmdOpenInbox:
		if t.callbacks.OnOpenInbox != nil {
			go t.callbacks.OnOpenInbox()
		}
	case menuCmdBackupNow:
		if t.callbacks.OnBackupNow != nil {
			go t.callbacks.OnBackupNow()
		}
	case menuCmdHide:
		if t.callbacks.OnHide != nil {
			go t.callbacks.OnHide()
		}
	case menuCmdQuit:
		if t.callbacks.OnQuit != nil {
			go t.callbacks.OnQuit()
		}
	}
}

func appendMenuItem(hMenu uintptr, flags uint32, id uintptr, label string) {
	var ptr uintptr
	if label != "" {
		if utf16, err := syscall.UTF16PtrFromString(label); err == nil {
			ptr = uintptr(unsafe.Pointer(utf16))
		}
	}
	procAppendMenuW.Call(hMenu, uintptr(flags), id, ptr)
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	trayRegistryMu.RLock()
	t := trayRegistry[hwnd]
	trayRegistryMu.RUnlock()

	if t != nil {
		if t.taskbarCreatedId != 0 && msg == t.taskbarCreatedId {
			t.addIcon()
			return 0
		}
		switch msg {
		case wmTrayCallback:
			switch uint32(lParam) {
			case wmLButtonUp, wmLButtonDblClk:
				if t.callbacks.OnToggle != nil {
					go t.callbacks.OnToggle()
				}
			case wmRButtonUp, wmContextMenu:
				t.showContextMenu(hwnd)
			}
			return 0
		case wmClose:
			t.removeIcon()
			procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		}
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (t *TrayIcon) Stop() {
	if t == nil {
		return
	}
	<-t.readyCh

	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	t.stopped = true
	hwnd := t.hwnd
	t.mu.Unlock()

	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
		select {
		case <-t.doneCh:
		case <-time.After(1 * time.Second):
		}
	}
}
