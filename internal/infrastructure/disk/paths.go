package disk

import (
	"errors"
	"io/fs"
	"path"
	"strings"
	"syscall"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const codePath = "file.path"

func invalidPath(name, problem, fix string) *fault.Error {
	return fault.Newf(fault.Invalid, codePath, "%q %s", name, problem).WithFix("%s", fix)
}

// validate accepts paths relative to the design folder that cannot name anything outside it or
// private to the tool.
func validate(name string) error {
	const fix = "send a path inside design/ with forward slashes, such as boards/cart.html"
	if strings.ContainsAny(name, "\\\x00") {
		return invalidPath(name, "has a backslash or a NUL character", fix)
	}
	for segment := range strings.SplitSeq(name, "/") {
		if segment == "" {
			return invalidPath(name, "is empty, absolute or has an empty segment", fix)
		}
		if hidden(segment) {
			return invalidPath(name, `has a segment that starts with "."`, fix)
		}
	}
	return nil
}

func hidden(segment string) bool { return strings.HasPrefix(segment, ".") }

// backup tells the files that editors leave around while saving.
func backup(name string) bool {
	base := path.Base(name)
	return strings.HasSuffix(base, "~") || strings.HasSuffix(base, ".swp") || strings.HasSuffix(base, ".tmp")
}

// absent tells that there is nothing at a path, also when a file stands where a folder would.
func absent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// check validates a path and refuses it when a link among its folders leads outside.
func (f *Folder) check(name string) error {
	if err := validate(name); err != nil {
		return err
	}
	_, err := f.root.Stat(path.Dir(name))
	if err == nil || absent(err) || errors.Is(err, fs.ErrPermission) {
		return nil
	}
	return invalidPath(name, "leaves the design folder through a link", "use a path whose folders are inside design/")
}
