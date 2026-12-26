package main

import (
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// worker runs all DLL calls on one OS thread, as VoicemeeterRemote.h requires
// for VBVMR_MacroButton_IsDirty and VBVMR_IsParametersDirty.
type worker struct {
	d    *dll
	jobs chan func()
}

func newRemote() remote {
	w := &worker{jobs: make(chan func())}
	go func() {
		runtime.LockOSThread()
		for f := range w.jobs {
			f()
		}
	}()
	w.do(func() { w.d = newDLL() })
	return w
}

func (w *worker) do(f func()) {
	done := make(chan struct{})
	w.jobs <- func() { defer close(done); f() }
	<-done
}

func (w *worker) get(button int) (on, ok bool) {
	w.do(func() { on, ok = w.d.get(button) })
	return
}

func (w *worker) set(button int, on bool) (ok bool) {
	w.do(func() { ok = w.d.set(button, on) })
	return
}

func (w *worker) getParam(name string) (v float32, ok bool) {
	w.do(func() { v, ok = w.d.getParam(name) })
	return
}

func (w *worker) setParam(name string, v float32) (ok bool) {
	w.do(func() { ok = w.d.setParam(name, v) })
	return
}

func (w *worker) channels() (list []channel) {
	w.do(func() { list = w.d.channels() })
	return
}

func (w *worker) running() (ok bool) {
	w.do(func() { ok = w.d.running() })
	return
}

// macroAppRunning looks for the process of the MacroButtons app, because the
// Remote API does not tell whether it is running.
func (w *worker) macroAppRunning() bool {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		log.Print(err)
		return true // unknown: keep the keys usable
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		if strings.HasPrefix(name, "voicemeetermacrobuttons") {
			return true
		}
	}
	return false
}

func (w *worker) close() { w.do(w.d.close) }

// macros reads the MacroButtons configuration, strictly read-only. The Documents
// folder may be redirected, so Windows is asked for its location.
func (w *worker) macros() []macro {
	docs, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		log.Print(err)
		return []macro{}
	}
	b, err := os.ReadFile(filepath.Join(docs, "Voicemeeter", "MacroButtonConfig.xml"))
	if err != nil {
		log.Print(err)
		return []macro{}
	}
	return parseMacros(b)
}

type dll struct {
	login, logout, dirty, getStatus, setStatus          *syscall.LazyProc
	paramsDirty, getFloat, setFloat, getString, getType *syscall.LazyProc
	loaded, loggedIn, online                            bool
	retry                                               time.Time
	loginAt                                             time.Time
}

func dllPath() string {
	const sub = `Microsoft\Windows\CurrentVersion\Uninstall\VB:Voicemeeter {17359A74-1236-5467}`
	for _, root := range []string{`SOFTWARE\WOW6432Node\`, `SOFTWARE\`} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, root+sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		s, _, err := k.GetStringValue("UninstallString")
		k.Close()
		if err == nil {
			return filepath.Join(filepath.Dir(strings.Trim(s, `"`)), "VoicemeeterRemote64.dll")
		}
	}
	return `C:\Program Files (x86)\VB\Voicemeeter\VoicemeeterRemote64.dll`
}

func newDLL() *dll {
	path := dllPath()
	l := syscall.NewLazyDLL(path)
	d := &dll{
		login: l.NewProc("VBVMR_Login"), logout: l.NewProc("VBVMR_Logout"),
		dirty:       l.NewProc("VBVMR_MacroButton_IsDirty"),
		getStatus:   l.NewProc("VBVMR_MacroButton_GetStatus"),
		setStatus:   l.NewProc("VBVMR_MacroButton_SetStatus"),
		paramsDirty: l.NewProc("VBVMR_IsParametersDirty"),
		getFloat:    l.NewProc("VBVMR_GetParameterFloat"),
		setFloat:    l.NewProc("VBVMR_SetParameterFloat"),
		getString:   l.NewProc("VBVMR_GetParameterStringW"),
		getType:     l.NewProc("VBVMR_GetVoicemeeterType"),
	}
	for _, p := range []*syscall.LazyProc{
		d.login, d.logout, d.dirty, d.getStatus, d.setStatus,
		d.paramsDirty, d.getFloat, d.setFloat, d.getString, d.getType,
	} {
		if err := p.Find(); err != nil {
			log.Printf("%s: %v", path, err)
			return d
		}
	}
	d.loaded = true
	return d
}

// ready logs in when needed. Return codes: 0 = ok, 1 = ok but VoiceMeeter not running yet.
func (d *dll) ready() bool {
	if !d.loaded {
		return false
	}
	if !d.loggedIn {
		if time.Now().Before(d.retry) {
			return false
		}
		r, _, _ := d.login.Call()
		log.Printf("login: %d", int32(r))
		if int32(r) < 0 {
			d.retry = time.Now().Add(5 * time.Second)
			return false
		}
		d.loggedIn, d.loginAt = true, time.Now()
	}
	d.dirty.Call()                                      // refreshes the cached button states
	r, _, _ := d.paramsDirty.Call()                     // and the cached parameters
	d.online = int32(r) >= 0                            // negative: no server
	return time.Since(d.loginAt) > 500*time.Millisecond // first values arrive shortly after login
}

// running tells whether VoiceMeeter is running. The login alone also succeeds without it.
func (d *dll) running() bool {
	d.ready()
	if !d.loggedIn || !d.online {
		return false
	}
	var t int32
	r, _, _ := d.getType.Call(uintptr(unsafe.Pointer(&t)))
	return int32(r) == 0
}

func (d *dll) get(button int) (bool, bool) {
	if !d.ready() {
		return false, false
	}
	var v float32
	r, _, _ := d.getStatus.Call(uintptr(button), uintptr(unsafe.Pointer(&v)), 0)
	return v != 0, int32(r) == 0
}

func (d *dll) set(button int, on bool) bool {
	if !d.ready() {
		return false
	}
	var v float32
	if on {
		v = 1
	}
	// Go copies the first four arguments into the XMM registers as well, so the float arrives correctly.
	r, _, _ := d.setStatus.Call(uintptr(button), uintptr(math.Float32bits(v)), 0)
	return int32(r) == 0
}

func (d *dll) getParam(name string) (float32, bool) {
	n, err := syscall.BytePtrFromString(name)
	if err != nil || !d.ready() {
		return 0, false
	}
	var v float32
	r, _, _ := d.getFloat.Call(uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&v)))
	return v, int32(r) == 0
}

func (d *dll) setParam(name string, v float32) bool {
	n, err := syscall.BytePtrFromString(name)
	if err != nil || !d.ready() {
		return false
	}
	r, _, _ := d.setFloat.Call(uintptr(unsafe.Pointer(n)), uintptr(math.Float32bits(v)))
	return int32(r) == 0
}

func (d *dll) label(id string) string {
	n, err := syscall.BytePtrFromString(id + ".Label")
	if err != nil {
		return ""
	}
	var buf [512]uint16
	if r, _, _ := d.getString.Call(uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&buf[0]))); int32(r) != 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(buf[:]))
}

func (d *dll) channels() []channel {
	if !d.ready() {
		return []channel{}
	}
	var t int32
	if r, _, _ := d.getType.Call(uintptr(unsafe.Pointer(&t))); int32(r) != 0 {
		return []channel{}
	}
	switch t {
	case 1: // VoiceMeeter
		return channelList(2, 1, 1, 1, d.label)
	case 2: // Banana
		return channelList(3, 2, 3, 2, d.label)
	case 3: // Potato
		return channelList(5, 3, 5, 3, d.label)
	}
	log.Printf("unknown VoiceMeeter type %d", t)
	return []channel{}
}

func (d *dll) close() {
	if d.loggedIn {
		d.logout.Call()
	}
}
