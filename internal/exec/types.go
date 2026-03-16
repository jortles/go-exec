//go:build windows

package exec

import "io"

type Method int

const (
	MethodWMI    Method = iota + 1
	MethodWinRM
	MethodPsExec
)

// Options configures a remote execution request.
type Options struct {
	Method   Method
	Target   string    // hostname or IP
	Username string    // DOMAIN\user or user@domain
	Password string
	Hash     string    // NTLM hash (LM:NTLM or just NTLM part) for pass-the-hash
	Command  string    // command to run on the remote target
	Port     int       // override default port (WinRM: 5985, SMB: 445)
	HTTPS    bool      // use HTTPS for WinRM (port 5986)
	Out      io.Writer // where to write command output (nil = os.Stdout)
}
