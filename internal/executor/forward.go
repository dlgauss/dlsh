package executor

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

const (
	defaultBindAddress = "127.0.0.1"
	defaultRemoteHost  = "127.0.0.1"
)

var forwardHostPattern = regexp.MustCompile(`^[A-Za-z0-9*][A-Za-z0-9._-]*$`)

// ForwardCmd builds an ssh port forwarding command.
func ForwardCmd(host db.Host, fwd db.PortForward) *exec.Cmd {
	return exec.Command("ssh", forwardArgs(host, fwd)...)
}

// TunnelArgs builds ssh arguments for an unattended, supervised tunnel. It
// never prompts, exits if the port cannot be bound, detects a dead connection
// within 45s, and uses its own connection rather than any shared control master.
func TunnelArgs(host db.Host, fwd db.PortForward) []string {
	return append([]string{
		"-o", "BatchMode=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
		"-o", "LogLevel=ERROR",
	}, forwardArgs(host, fwd)...)
}

func forwardArgs(host db.Host, fwd db.PortForward) []string {
	args := []string{"-N", "-L", FormatForwardSpec(fwd)}

	if host.Port != 22 {
		args = append(args, "-p", fmt.Sprintf("%d", host.Port))
	}
	if host.IdentityKey != "" {
		args = append(args, "-i", host.IdentityKey)
	}
	if host.ProxyJump != "" {
		args = append(args, "-J", host.ProxyJump)
	}

	return append(args, fmt.Sprintf("%s@%s", host.Username, host.Hostname))
}

// FormatForwardSpec renders a forward in ssh -L syntax.
func FormatForwardSpec(fwd db.PortForward) string {
	spec := fmt.Sprintf("%d:%s:%d", fwd.LocalPort, fwd.RemoteHost, fwd.RemotePort)
	if fwd.BindAddress != "" {
		spec = fwd.BindAddress + ":" + spec
	}
	return spec
}

// ParseForwardSpec parses a forward written in any of these forms:
//
//	7432                          127.0.0.1:7432 -> 127.0.0.1:7432
//	0.0.0.0:7432                  0.0.0.0:7432   -> 127.0.0.1:7432
//	8080:80                       127.0.0.1:8080 -> 127.0.0.1:80
//	8080:db.internal:5432         127.0.0.1:8080 -> db.internal:5432
//	0.0.0.0:7432:127.0.0.1:7432   0.0.0.0:7432   -> 127.0.0.1:7432
//
// A pasted ssh command also works: only the value after -L is used.
func ParseForwardSpec(input string) (db.PortForward, error) {
	spec := strings.TrimSpace(input)
	fields := strings.Fields(spec)
	for i, field := range fields {
		if field == "-L" && i+1 < len(fields) {
			spec = fields[i+1]
			break
		}
	}

	fwd := db.PortForward{BindAddress: defaultBindAddress, RemoteHost: defaultRemoteHost}
	var err error
	parts := strings.Split(spec, ":")

	switch len(parts) {
	case 1:
		if fwd.LocalPort, err = parsePort(parts[0]); err != nil {
			return fwd, err
		}
		fwd.RemotePort = fwd.LocalPort
	case 2:
		if _, numErr := strconv.Atoi(parts[0]); numErr == nil {
			if fwd.LocalPort, err = parsePort(parts[0]); err != nil {
				return fwd, err
			}
			if fwd.RemotePort, err = parsePort(parts[1]); err != nil {
				return fwd, err
			}
		} else {
			fwd.BindAddress = parts[0]
			if fwd.LocalPort, err = parsePort(parts[1]); err != nil {
				return fwd, err
			}
			fwd.RemotePort = fwd.LocalPort
		}
	case 3:
		if fwd.LocalPort, err = parsePort(parts[0]); err != nil {
			return fwd, err
		}
		fwd.RemoteHost = parts[1]
		if fwd.RemotePort, err = parsePort(parts[2]); err != nil {
			return fwd, err
		}
	case 4:
		fwd.BindAddress = parts[0]
		if fwd.LocalPort, err = parsePort(parts[1]); err != nil {
			return fwd, err
		}
		fwd.RemoteHost = parts[2]
		if fwd.RemotePort, err = parsePort(parts[3]); err != nil {
			return fwd, err
		}
	default:
		return fwd, fmt.Errorf("use [bind:]port[:host:port], e.g. 0.0.0.0:7432:127.0.0.1:7432")
	}

	if !forwardHostPattern.MatchString(fwd.BindAddress) {
		return fwd, fmt.Errorf("invalid listen address %q", fwd.BindAddress)
	}
	if !forwardHostPattern.MatchString(fwd.RemoteHost) {
		return fwd, fmt.Errorf("invalid target host %q", fwd.RemoteHost)
	}
	return fwd, nil
}

func parsePort(s string) (int, error) {
	port, err := strconv.Atoi(s)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port %q (must be 1-65535)", s)
	}
	return port, nil
}

// IsExposedBind reports whether a forward listens on every network interface.
func IsExposedBind(bind string) bool {
	return bind == "0.0.0.0" || bind == "*"
}

// ProbeAddr returns a local address that accepts connections once the forward
// is listening.
func ProbeAddr(fwd db.PortForward) string {
	host := fwd.BindAddress
	if host == "" || IsExposedBind(host) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(fwd.LocalPort))
}
