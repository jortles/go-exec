//go:build windows

package exec

import (
	"fmt"
	"io"
	"os"

	"github.com/masterzen/winrm"
)

func RunWinRM(opts Options) error {
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	port := opts.Port
	if port == 0 {
		if opts.HTTPS {
			port = 5986
		} else {
			port = 5985
		}
	}

	endpoint := winrm.NewEndpoint(opts.Target, port, opts.HTTPS, true, nil, nil, nil, 0)

	var client *winrm.Client
	var err error

	if opts.Hash != "" {
		// Pass-the-hash via NTLM: pass the hash as the password; NTLM transport will use it
		params := winrm.DefaultParameters
		params.TransportDecorator = func() winrm.Transporter {
			return &winrm.ClientNTLM{}
		}
		client, err = winrm.NewClientWithParameters(endpoint, opts.Username, opts.Hash, params)
	} else {
		client, err = winrm.NewClient(endpoint, opts.Username, opts.Password)
	}
	if err != nil {
		return fmt.Errorf("winrm new client: %w", err)
	}

	stdout, stderr, _, err := client.RunWithString(opts.Command, "")
	if err != nil {
		return fmt.Errorf("winrm run: %w", err)
	}

	if stdout != "" {
		io.WriteString(out, stdout)
	}
	if stderr != "" {
		io.WriteString(out, stderr)
	}
	return nil
}
