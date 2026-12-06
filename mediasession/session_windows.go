//go:build windows

package mediasession

import (
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jdbnet/icetray/logger"
)

var (
	combase                    = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")
)

var (
	iidSMTCInterop = windows.GUID{Data1: 0xddb0472d, Data2: 0xc911, Data3: 0x4211, Data4: [8]byte{0x80, 0x8c, 0xc5, 0xb6, 0xb5, 0xd1, 0xe7, 0xd0}}
	iidSMTC        = windows.GUID{Data1: 0x99fa3ff4, Data2: 0x1742, Data3: 0x42a6, Data4: [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
	iidUpdater     = windows.GUID{Data1: 0x8abbc53e, Data2: 0xfa55, Data3: 0x4ecf, Data4: [8]byte{0xad, 0x8e, 0xc9, 0x84, 0xe5, 0xdd, 0x15, 0x50}}
	iidMusic       = windows.GUID{Data1: 0x6bbf0c59, Data2: 0xd0a0, Data3: 0x4d26, Data4: [8]byte{0x92, 0xa0, 0xf9, 0x78, 0xe1, 0xd1, 0x8e, 0x7b}}
	iidButtonArgs  = windows.GUID{Data1: 0xb7f47116, Data2: 0xa56f, Data3: 0x4dc8, Data4: [8]byte{0x9e, 0x11, 0x92, 0x03, 0x1f, 0x4a, 0x87, 0xc2}}
)

const (
	statusClosed  = 0
	statusStopped = 2
	statusPlaying = 3
	statusPaused  = 4
	typeMusic     = 1
)

type winButtonHandler struct {
	vt  *winButtonVtbl
	ref uintptr
}

type winButtonVtbl struct {
	query, addRef, release, invoke uintptr
}

var (
	winMu      sync.Mutex
	winHandle  uintptr
	winCmds    Commands
	winControl unsafe.Pointer
	winHandler *winButtonHandler
	winInited  bool
)

func Open(cmds Commands) {
	winMu.Lock()
	winCmds = cmds
	handle := winHandle
	winMu.Unlock()
	if handle != 0 {
		ensureControl(handle)
	}
}

func SetWindowHandle(handle uintptr) {
	winMu.Lock()
	winHandle = handle
	cmds := winCmds
	winMu.Unlock()
	if handle != 0 && cmds != nil {
		ensureControl(handle)
	}
}

func Update(snap Snapshot) {
	winMu.Lock()
	handle := winHandle
	ctrl := winControl
	winMu.Unlock()
	if ctrl == nil && handle != 0 {
		ensureControl(handle)
		winMu.Lock()
		ctrl = winControl
		winMu.Unlock()
	}
	if ctrl == nil {
		return
	}
	enabled := uintptr(1)
	call(ctrl, 11, enabled) // put_IsEnabled
	call(ctrl, 13, enabled) // put_IsPlayEnabled
	call(ctrl, 15, enabled) // put_IsStopEnabled
	call(ctrl, 17, enabled) // put_IsPauseEnabled
	skip := uintptr(0)
	if snap.CanSkip {
		skip = 1
	}
	call(ctrl, 25, skip) // put_IsPreviousEnabled
	call(ctrl, 27, skip) // put_IsNextEnabled

	status := uintptr(statusStopped)
	switch snap.Status {
	case StatusPlaying:
		status = statusPlaying
	case StatusPaused:
		status = statusPaused
	}
	call(ctrl, 7, status)

	updater := query(ctrl, 8, iidUpdater) // get_DisplayUpdater
	if updater == nil {
		return
	}
	defer release(updater)
	call(updater, 7, typeMusic) // put_Type
	music := query(updater, 12, iidMusic)
	if music != nil {
		setHString(music, 7, snap.Title)
		setHString(music, 11, snap.Artist)
		release(music)
	}
	if snap.ArtPath != "" {
		if thumb := streamFromFile(snap.ArtPath); thumb != nil {
			callPtr(updater, 11, thumb)
			release(thumb)
		}
	}
	call(updater, 17) // Update
}

func Close() {
	winMu.Lock()
	ctrl := winControl
	winControl = nil
	winMu.Unlock()
	if ctrl != nil {
		call(ctrl, 7, statusClosed)
		release(ctrl)
	}
}

func ensureControl(hwnd uintptr) {
	winMu.Lock()
	if winControl != nil {
		winMu.Unlock()
		return
	}
	winMu.Unlock()

	if !winInited {
		ret, _, _ := procRoInitialize.Call(1)
		if ret != 0 && ret != 1 {
			logger.Log("SMTC RoInitialize failed")
		}
		winInited = true
	}
	className := winString("Windows.Media.SystemMediaTransportControls")
	if className == 0 {
		return
	}
	defer windowsDeleteString(className)
	var factory unsafe.Pointer
	hr, _, _ := procRoGetActivationFactory.Call(className, uintptr(unsafe.Pointer(&iidSMTCInterop)), uintptr(unsafe.Pointer(&factory)))
	if hr != 0 || factory == nil {
		logger.Log("SMTC activation factory unavailable")
		return
	}
	defer release(factory)
	var ctrl unsafe.Pointer
	hr = callHR(factory, 6, hwnd, uintptr(unsafe.Pointer(&iidSMTC)), uintptr(unsafe.Pointer(&ctrl)))
	if hr != 0 || ctrl == nil {
		logger.Log("SMTC GetForWindow failed")
		return
	}
	handler := newButtonHandler()
	var token int64
	if callHR(ctrl, 32, uintptr(unsafe.Pointer(handler)), uintptr(unsafe.Pointer(&token))) != 0 {
		logger.Log("SMTC button handler was not registered")
	}
	winMu.Lock()
	winControl = ctrl
	winHandler = handler
	winMu.Unlock()
}

func newButtonHandler() *winButtonHandler {
	h := &winButtonHandler{ref: 1}
	h.vt = &winButtonVtbl{
		query:   syscall.NewCallback(winQuery),
		addRef:  syscall.NewCallback(winAddRef),
		release: syscall.NewCallback(winRelease),
		invoke:  syscall.NewCallback(winInvoke),
	}
	return h
}

func winQuery(this *winButtonHandler, _ *windows.GUID, out **winButtonHandler) uintptr {
	if out == nil {
		return 0x80004003
	}
	*out = this
	winAddRef(this)
	return 0
}

func winAddRef(this *winButtonHandler) uintptr {
	this.ref++
	return this.ref
}

func winRelease(this *winButtonHandler) uintptr {
	if this.ref > 0 {
		this.ref--
	}
	return this.ref
}

func winInvoke(_ *winButtonHandler, _ unsafe.Pointer, args unsafe.Pointer) uintptr {
	if args == nil {
		return 0
	}
	buttonArgs := query(args, 0, iidButtonArgs)
	target := args
	if buttonArgs != nil {
		target = buttonArgs
		defer release(buttonArgs)
	}
	var button int32
	callHR(target, 6, uintptr(unsafe.Pointer(&button)))
	winMu.Lock()
	cmds := winCmds
	winMu.Unlock()
	if cmds == nil {
		return 0
	}
	switch button {
	case 0:
		cmds.MediaPlay()
	case 1:
		cmds.MediaPause()
	case 2:
		cmds.MediaStop()
	case 6:
		cmds.MediaNext()
	case 7:
		cmds.MediaPrevious()
	}
	return 0
}

func query(obj unsafe.Pointer, slot int, iid windows.GUID) unsafe.Pointer {
	var out unsafe.Pointer
	if slot == 0 {
		vt := *(**[1]uintptr)(obj)
		hr, _, _ := syscall.SyscallN(vt[0], uintptr(obj), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&out)))
		if hr != 0 {
			return nil
		}
		return out
	}
	vt := *(**[16]uintptr)(obj)
	hr, _, _ := syscall.SyscallN(vt[slot], uintptr(obj), uintptr(unsafe.Pointer(&out)))
	if hr != 0 || out == nil {
		return nil
	}
	return out
}

func call(obj unsafe.Pointer, slot int, args ...uintptr) {
	_ = callHR(obj, slot, args...)
}

func callPtr(obj unsafe.Pointer, slot int, ptr unsafe.Pointer) {
	_ = callHR(obj, slot, uintptr(ptr))
}

func callHR(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	if obj == nil {
		return 0x80004003
	}
	vt := *(**[40]uintptr)(obj)
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(obj))
	all = append(all, args...)
	hr, _, _ := syscall.SyscallN(vt[slot], all...)
	return hr
}

func release(obj unsafe.Pointer) {
	if obj == nil {
		return
	}
	vt := *(**[3]uintptr)(obj)
	_, _, _ = syscall.SyscallN(vt[2], uintptr(obj))
}

func setHString(obj unsafe.Pointer, slot int, value string) {
	hs := winString(value)
	if hs == 0 && value != "" {
		return
	}
	defer windowsDeleteString(hs)
	call(obj, slot, hs)
}

func winString(value string) uintptr {
	if value == "" {
		return 0
	}
	utf16, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return 0
	}
	var out uintptr
	hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(utf16)), uintptr(len([]rune(value))), uintptr(unsafe.Pointer(&out)))
	if hr != 0 {
		return 0
	}
	return out
}

func windowsDeleteString(hs uintptr) {
	if hs != 0 {
		_, _, _ = procWindowsDeleteString.Call(hs)
	}
}

func streamFromFile(path string) unsafe.Pointer {
	className := winString("Windows.Storage.StorageFile")
	if className == 0 {
		return nil
	}
	defer windowsDeleteString(className)
	var statics unsafe.Pointer
	fileStatics := windows.GUID{Data1: 0x5984c710, Data2: 0xdaf2, Data3: 0x43c8, Data4: [8]byte{0x8b, 0xb4, 0xa4, 0xd3, 0xea, 0xcf, 0xd0, 0x3f}}
	hr, _, _ := procRoGetActivationFactory.Call(className, uintptr(unsafe.Pointer(&fileStatics)), uintptr(unsafe.Pointer(&statics)))
	if hr != 0 || statics == nil {
		return nil
	}
	defer release(statics)
	hs := winString(path)
	defer windowsDeleteString(hs)
	var op unsafe.Pointer
	if callHR(statics, 6, hs, uintptr(unsafe.Pointer(&op))) != 0 || op == nil {
		return nil
	}
	defer release(op)
	file := asyncResult(op)
	if file == nil {
		return nil
	}
	defer release(file)

	refClass := winString("Windows.Storage.Streams.RandomAccessStreamReference")
	if refClass == 0 {
		return nil
	}
	defer windowsDeleteString(refClass)
	var refStatics unsafe.Pointer
	refIID := windows.GUID{Data1: 0x857309dc, Data2: 0x3fbf, Data3: 0x4e7d, Data4: [8]byte{0x98, 0x6f, 0xef, 0x3b, 0x1a, 0x07, 0xa9, 0x64}}
	hr, _, _ = procRoGetActivationFactory.Call(refClass, uintptr(unsafe.Pointer(&refIID)), uintptr(unsafe.Pointer(&refStatics)))
	if hr != 0 || refStatics == nil {
		return nil
	}
	defer release(refStatics)
	var ref unsafe.Pointer
	if callHR(refStatics, 6, uintptr(file), uintptr(unsafe.Pointer(&ref))) != 0 {
		return nil
	}
	return ref
}

func asyncResult(op unsafe.Pointer) unsafe.Pointer {
	iidAsyncInfo := windows.GUID{Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	info := query(op, 0, iidAsyncInfo)
	if info == nil {
		return nil
	}
	defer release(info)
	var status int32
	if callHR(info, 7, uintptr(unsafe.Pointer(&status))) != 0 || status != 1 {
		return nil
	}
	var result unsafe.Pointer
	if callHR(op, 8, uintptr(unsafe.Pointer(&result))) != 0 {
		return nil
	}
	return result
}
