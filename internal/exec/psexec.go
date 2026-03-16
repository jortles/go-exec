//go:build windows

package exec

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

var mpr = windows.NewLazySystemDLL("mpr.dll")
var procWNetAddConnection2W = mpr.NewProc("WNetAddConnection2W")
var procWNetCancelConnection2W = mpr.NewProc("WNetCancelConnection2W")

// NETRESOURCE for WNetAddConnection2
type netResource struct {
	Scope       uint32
	Type        uint32
	DisplayType uint32
	Usage       uint32
	LocalName   *uint16
	RemoteName  *uint16
	Comment     *uint16
	Provider    *uint16
}

func wnetConnect(target, username, password string) error {
	remote, err := windows.UTF16PtrFromString(`\\` + target + `\IPC$`)
	if err != nil {
		return err
	}
	nr := netResource{
		Type:       0x00000001, // RESOURCETYPE_DISK
		RemoteName: remote,
	}
	var user, pass *uint16
	if username != "" {
		user, err = windows.UTF16PtrFromString(username)
		if err != nil {
			return err
		}
	}
	if password != "" {
		pass, err = windows.UTF16PtrFromString(password)
		if err != nil {
			return err
		}
	}
	r, _, _ := procWNetAddConnection2W.Call(
		uintptr(unsafe.Pointer(&nr)),
		uintptr(unsafe.Pointer(pass)),
		uintptr(unsafe.Pointer(user)),
		0,
	)
	if r != 0 {
		return fmt.Errorf("WNetAddConnection2 error 0x%x", r)
	}
	return nil
}

func wnetDisconnect(target string) {
	remote, err := windows.UTF16PtrFromString(`\\` + target + `\IPC$`)
	if err != nil {
		return
	}
	procWNetCancelConnection2W.Call(uintptr(unsafe.Pointer(remote)), 0, 1)
}

func randomSvcName() string {
	const chars = "abcdefghijklmnopqrstuvwxyz"
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	b := make([]byte, 8)
	for i := range b {
		b[i] = chars[r.Intn(len(chars))]
	}
	return string(b)
}

func RunPsExec(opts Options) error {
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	// Authenticate to IPC$ if credentials provided
	if opts.Username != "" {
		if err := wnetConnect(opts.Target, opts.Username, opts.Password); err != nil {
			return fmt.Errorf("WNet connect to %s: %w", opts.Target, err)
		}
		defer wnetDisconnect(opts.Target)
	}

	// Connect to remote SCM
	m, err := mgr.ConnectRemote(opts.Target)
	if err != nil {
		return fmt.Errorf("connect SCM on %s: %w", opts.Target, err)
	}
	defer m.Disconnect()

	svcName := randomSvcName()

	// Wrap command so it runs via cmd.exe /c (fire-and-forget)
	var cmdline string
	lc := strings.ToLower(opts.Command)
	if strings.HasPrefix(lc, "cmd.exe") || strings.HasPrefix(lc, "powershell") {
		cmdline = opts.Command
	} else {
		cmdline = `cmd.exe /c ` + opts.Command
	}

	svc, err := m.CreateService(svcName, cmdline, mgr.Config{
		StartType:   mgr.StartManual,
		ServiceType: windows.SERVICE_WIN32_OWN_PROCESS,
		DisplayName: svcName,
	})
	if err != nil {
		return fmt.Errorf("create remote service: %w", err)
	}

	if err := svc.Start(); err != nil {
		svc.Delete()
		svc.Close()
		return fmt.Errorf("start remote service: %w", err)
	}

	fmt.Fprintf(out, "[+] PsExec service %q started on %s\n", svcName, opts.Target)

	// Brief wait then clean up — service will error out (expected)
	time.Sleep(2 * time.Second)
	svc.Control(windows.SERVICE_CONTROL_STOP)
	svc.Delete()
	svc.Close()

	fmt.Fprintf(out, "[+] Service cleaned up\n")
	return nil
}
