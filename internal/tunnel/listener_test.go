package tunnel

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// findListenerPID finds the child process listening on port using /proc. It
// skips the test where /proc is unavailable, such as on macOS.
func findListenerPID(t *testing.T, port int) int {
	t.Helper()
	data, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		t.Skip("requires /proc")
	}
	var inode string
	want := fmt.Sprintf(":%04X", port)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 9 && strings.HasSuffix(fields[1], want) && fields[3] == "0A" {
			inode = fields[9]
		}
	}
	if inode == "" {
		t.Fatalf("no listener on port %d", port)
	}

	fds, _ := filepath.Glob("/proc/[0-9]*/fd/*")
	for _, fd := range fds {
		if link, err := os.Readlink(fd); err == nil && link == "socket:["+inode+"]" {
			pid, err := strconv.Atoi(strings.Split(fd, "/")[2])
			if err == nil && pid != os.Getpid() {
				return pid
			}
		}
	}
	t.Fatalf("no process owns the listener on port %d", port)
	return 0
}
