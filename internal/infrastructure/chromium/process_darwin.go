package chromium

import (
	"os"
	"path/filepath"
	"syscall"
)

// applications are the browsers as macOS installs them, which puts nothing on the PATH.
var applications = []string{
	"Google Chrome.app/Contents/MacOS/Google Chrome",
	"Chromium.app/Contents/MacOS/Chromium",
	"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
}

// installed are the places where a browser is found besides the PATH.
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

// childAttributes puts Chromium in a group of its own. macOS cannot tie it to the life of the
// server; it leaves by itself when the server's end of the debugging pipe closes.
func childAttributes() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
