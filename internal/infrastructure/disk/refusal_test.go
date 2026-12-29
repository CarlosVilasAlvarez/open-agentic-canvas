package disk_test

import (
	"fmt"
	"io"
	"io/fs"
	"strings"
	"syscall"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/disk"
)

func TestRefusal(t *testing.T) {
	for errno, code := range map[syscall.Errno]string{
		syscall.EACCES: "files.denied", syscall.EPERM: "files.denied", syscall.EROFS: "files.readonly", syscall.ENOSPC: "files.full",
	} {
		f, ok := disk.Refusal(fmt.Errorf("save: %w", &fs.PathError{Op: "open", Path: "/home/ana/design/canvas.json", Err: errno}))
		if !ok || f.Code != code || !strings.HasSuffix(f.Message, " canvas.json") || f.Fix == "" {
			t.Errorf("%v: %+v", errno, f)
		}
	}
	if f, ok := disk.Refusal(io.ErrUnexpectedEOF); ok {
		t.Error(f)
	}
}
