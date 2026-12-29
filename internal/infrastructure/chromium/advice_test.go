package chromium

import (
	"errors"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

func TestHowToInstall(t *testing.T) {
	for _, c := range []struct{ system, release, want string }{
		{"darwin", "", "brew install --cask google-chrome"},
		{"linux", "PRETTY_NAME=\"Debian GNU/Linux 13\"\nID=debian\n", "apt install chromium`"},
		{"linux", "ID=ubuntu\nID_LIKE=debian\n", "google-chrome-stable_current_"},
		{"linux", "ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n", "google-chrome-stable_current_"},
		{"linux", "ID=fedora\n", "dnf install chromium"},
		{"linux", "ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n", "install Chrome from"},
		{"linux", "ID=manjaro\nID_LIKE=arch\n", "pacman -S chromium"},
		{"linux", "ID=other\n", "package manager of your system"},
		{"linux", "", "package manager of your system"},
	} {
		if got := howToInstall(c.system, c.release); !strings.Contains(got, c.want) {
			t.Errorf("%s %q: %s", c.system, c.release, got)
		}
	}
}

func TestStartFault_saysWhatToDoAboutEachReason(t *testing.T) {
	for said, want := range map[string][2]string{
		"Running as root without --no-sandbox is not supported.":                                                 {"as root", "as a normal user"},
		"No usable sandbox! Update your kernel":                                                                  {"sandbox", "`"},
		"Zygote process exited prematurely\nnoise\nnoise\nnoise":                                                 {"sandbox", "`"},
		"chrome: error while loading shared libraries: libnss3.so: cannot open shared object file: No such file": {"libnss3.so", "installed as a package"},
		"Command '/usr/bin/chromium-browser' requires the chromium snap to be installed.":                        {"snap", "not installed"},
		"fork/exec chrome: exec format error":                                                                    {"processor", "To install one"},
		"fork/exec chrome: permission denied":                                                                    {"may not run it", "ls -l /opt/chrome"},
		"something new":                                                                                          {"the end", "/opt/chrome --headless=new"},
	} {
		var f *fault.Error
		if err := startFault("/opt/chrome", said, "the end"); !errors.As(err, &f) || !strings.Contains(f.Message, want[0]) || !strings.Contains(f.Fix, want[1]) {
			t.Errorf("%s: %v", said, err)
		}
	}
	if fix := allowSandbox(true); !strings.Contains(fix, "seccomp=unconfined") {
		t.Error(fix)
	}
	if fix := allowSandbox(false); !strings.Contains(fix, "Ubuntu") || !strings.Contains(fix, "Debian") {
		t.Error(fix)
	}
}
