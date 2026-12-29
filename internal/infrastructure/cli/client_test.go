package cli

import (
	"errors"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

func TestMayListen_tellsASandboxApart(t *testing.T) {
	refusing := func(err error) func(string, string) (net.Listener, error) {
		return func(string, string) (net.Listener, error) {
			return nil, &net.OpError{Op: "listen", Err: os.NewSyscallError("socket", err)}
		}
	}
	err := mayListen(refusing(syscall.EPERM))
	var sandboxed *fault.Error
	if !errors.As(err, &sandboxed) || sandboxed.Code != codeShell || !strings.Contains(sandboxed.Fix, "MCP") {
		t.Errorf("got %v", err)
	}
	if err := mayListen(refusing(syscall.EMFILE)); err == nil || errors.As(err, &sandboxed) {
		t.Errorf("got %v", err)
	}
}
