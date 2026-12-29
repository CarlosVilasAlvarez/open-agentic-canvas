package chromium

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeMissing = "browser.missing"
	codeStart   = "browser.start"
	chromePage  = "https://www.google.com/chrome/"
)

// installers are the commands by the ID that /etc/os-release gives a distribution.
var installers = map[string]string{
	"debian": "run `sudo apt install chromium`",
	"ubuntu": "run `wget https://dl.google.com/linux/direct/google-chrome-stable_current_" + runtime.GOARCH +
		".deb && sudo apt install ./google-chrome-stable_current_" + runtime.GOARCH + ".deb`",
	"fedora": "run `sudo dnf install chromium`",
	"arch":   "run `sudo pacman -S chromium`",
	// The distributions like RHEL say that they are like Fedora too, but lack its package.
	"rhel": "install Chrome from " + chromePage,
}

// howToInstall says how to get a browser on a system, given its /etc/os-release if it has one.
func howToInstall(system, release string) string {
	if system == "darwin" {
		return "run `brew install --cask google-chrome`, or download it from " + chromePage
	}
	fields := map[string]string{}
	for line := range strings.Lines(release) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		fields[name] = strings.Trim(value, `"'`)
	}
	for _, id := range strings.Fields(fields["ID"] + " " + fields["ID_LIKE"]) {
		if how, ok := installers[id]; ok {
			return how
		}
	}
	return "install Chromium with the package manager of your system, or Chrome from " + chromePage
}

func howToInstallHere() string {
	release, _ := os.ReadFile("/etc/os-release") // Without it, the advice is general.
	return howToInstall(runtime.GOOS, string(release))
}

func missing(configured string) error {
	if configured != "" {
		return fault.Newf(fault.Unavailable, codeMissing, "OAC_CHROMIUM is %q, and there is no program there that can run", configured).
			WithFix("Set it to the full path of Chromium or Chrome, or unset it and oac will look for one. Then run `oac stop`: a running server keeps the old value")
	}
	return fault.New(fault.Unavailable, codeMissing,
		"no Chromium or Chrome was found on this computer. The canvas works without it, but oac needs one to take screenshots, check designs and play flows",
		"To install it, "+howToInstallHere()+". Then try again. If you have one in an unusual place, set OAC_CHROMIUM to its full path")
}

// reasons are what browsers say when they cannot start, what it means and what to do. The first that
// matches counts: a browser started by root complains about its sandbox too.
var reasons = []struct {
	said  *regexp.Regexp
	means string
	fix   func(binary string) string
}{
	{regexp.MustCompile(`(?i)running as root`), "it does not run as root without turning its sandbox off", func(string) string {
		return "Run oac as a normal user"
	}},
	{regexp.MustCompile(`(?i)sandbox|zygote`), "this system does not let it make its sandbox, which keeps the pages it opens apart from your files", func(string) string {
		return allowSandbox(isContainer())
	}},
	{regexp.MustCompile(`(?i)[^ ]+: cannot open shared object file`), "", func(string) string {
		return "The system lacks that library. A browser installed as a package brings the ones it needs: " + howToInstallHere()
	}},
	{regexp.MustCompile(`(?i)requires the .*snap.*`), "", func(string) string {
		return "That command only stands for a snap that is not installed. Instead, " + howToInstallHere()
	}},
	{regexp.MustCompile(`(?i)exec format error`), "it is for another kind of processor", func(string) string {
		return "To install one for this computer, " + howToInstallHere()
	}},
	{regexp.MustCompile(`(?i)permission denied`), "this user may not run it", func(binary string) string {
		return "See who may with `ls -l " + binary + "`"
	}},
}

func isContainer() bool {
	return slices.ContainsFunc([]string{"/.dockerenv", "/run/.containerenv"}, func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	})
}

func allowSandbox(isContainer bool) string {
	if isContainer {
		return "Start the container with `--security-opt seccomp=unconfined`, which lets programs inside it make sandboxes"
	}
	return "On Ubuntu, Chrome from its .deb package has the permission: " + installers["ubuntu"] +
		". On Debian, run `sudo apt install chromium-sandbox`"
}

// startFault explains why a browser could not start from everything it said, or else from its end.
func startFault(binary, said, ending string) error {
	reason, fix := ending, "Run `"+binary+" --headless=new --dump-dom about:blank` to see the whole error"
	for _, known := range reasons {
		if found := known.said.FindString(said + "\n" + ending); found != "" {
			reason, fix = cmp.Or(known.means, found), known.fix(binary)
			break
		}
	}
	return fault.Newf(fault.Unavailable, codeStart, "%s was found but could not start: %s", filepath.Base(binary), reason).WithFix("%s", fix)
}
