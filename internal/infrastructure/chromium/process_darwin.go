package chromium

import (
	"os"
	"path/filepath"
	"syscall"
)

// macOS installs browsers outside the PATH.
var applications = []string{
	"Google Chrome.app/Contents/MacOS/Google Chrome",
	"Chromium.app/Contents/MacOS/Chromium",
	"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
}

func installed() []string {
	folders := []string{"/Applications"}
	// Without a home folder there is only the shared one to look in.
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders, filepath.Join(home, "Applications"))
	}
	var paths []string
	for _, folder := range folders {
		for _, application := range applications {
			paths = append(paths, filepath.Join(folder, application))
		}
	}
	return paths
}

// macOS cannot tie a child to its parent's life; Chromium exits when its debugging pipe closes.
func childAttributes() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
