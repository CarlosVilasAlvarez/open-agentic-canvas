package disk

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const temporaryPrefix = ".oac-"

var refusals = []struct {
	cause              error
	code, message, fix string
}{
	{
		fs.ErrPermission, "files.denied", "oac has no permission for ",
		"oac writes in the design folder of the project. See whose it is with `ls -ld . design design/.oac`, and run oac as that user or in a folder of yours",
	},
	{syscall.EROFS, "files.readonly", "this disk is read-only: ", "Move the project to a disk where you can write"},
	{syscall.ENOSPC, "files.full", "the disk is full: ", "Free some space on it and try again"},
}

func Refusal(err error) (*fault.Error, bool) {
	var path *fs.PathError
	if !errors.As(err, &path) {
		return nil, false
	}
	for _, r := range refusals {
		if errors.Is(err, r.cause) {
			name := path.Path
			if strings.HasPrefix(filepath.Base(name), temporaryPrefix) {
				name = filepath.Dir(name)
			}
			return fault.New(fault.Unavailable, r.code, r.message+filepath.Base(name), r.fix), true
		}
	}
	return nil, false
}
