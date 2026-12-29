//go:build integration

// Package install_test runs install.sh against a release served from this machine.
package install_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const (
	repository = "../../.."
	tag        = "v0.1.0"
)

var host = runtime.GOOS + "_" + runtime.GOARCH

// release is the files of one release as GitHub serves them.
type release struct {
	files  map[string][]byte
	latest string
}

func (r release) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if request.URL.Path == "/releases/latest" {
		http.Redirect(w, request, r.latest, http.StatusFound)
		return
	}
	if strings.HasPrefix(request.URL.Path, "/releases/tag/") || request.URL.Path == "/releases" {
		return
	}
	data, ok := r.files[request.URL.Path]
	if !ok {
		http.NotFound(w, request)
		return
	}
	_, _ = w.Write(data)
}

var built []byte

// binary is oac as a release builds it.
func binary(t *testing.T) []byte {
	t.Helper()
	if built != nil {
		return built
	}
	out := filepath.Join(t.TempDir(), "oac")
	build := exec.Command("go", "build", "-ldflags", "-s -w -X main.version="+tag, "-o", out, "./cmd/oac")
	build.Dir = repository
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if said, err := build.CombinedOutput(); err != nil {
		t.Fatal(err, string(said))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	built = data
	return built
}

// packed is the archive that `make dist` makes.
func packed(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	for name, data := range map[string][]byte{"LICENSE": []byte("licence"), "oac": binary(t)} {
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	for _, closer := range []io.Closer{archive, zipped} {
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

func published(t *testing.T) release {
	t.Helper()
	archive := packed(t)
	name := "oac_" + tag + "_" + host + ".tar.gz"
	return release{latest: "/releases/tag/" + tag, files: map[string][]byte{
		"/releases/download/" + tag + "/" + name:    archive,
		"/releases/download/" + tag + "/SHA256SUMS": fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(archive), name),
	}}
}

// machine is a home, the programs on its PATH and a release to install from.
type machine struct {
	t                 *testing.T
	home, tools, temp string
	environment       []string
}

// tools are what the script may use besides the shell, without a downloader.
var tools = []string{"awk", "sed", "tail", "tr", "tar", "gzip", "mktemp", "uname", "mkdir", "cp", "chmod", "mv", "rm", "sha256sum", "shasum"}

func newMachine(t *testing.T, served release, downloader ...string) *machine {
	t.Helper()
	server := httptest.NewServer(served)
	t.Cleanup(server.Close)
	m := &machine{t: t, home: t.TempDir(), tools: t.TempDir(), temp: t.TempDir()}
	for _, name := range tools {
		if path, err := exec.LookPath(name); err == nil {
			m.link(name, path)
		}
	}
	if len(downloader) == 0 {
		downloader = []string{"curl", need(t, "curl")}
	}
	m.link(downloader[0], downloader[1])
	m.environment = []string{"HOME=" + m.home, "TMPDIR=" + m.temp, "OAC_BASE_URL=" + server.URL}
	return m
}

func need(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skip("needs " + name)
	}
	return path
}

func (m *machine) link(name, path string) {
	m.t.Helper()
	if err := os.Symlink(path, filepath.Join(m.tools, name)); err != nil {
		m.t.Fatal(err)
	}
}

// fake puts a program that prints a text in front of the real one.
func (m *machine) fake(name, script string) {
	m.t.Helper()
	path := filepath.Join(m.tools, name)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		m.t.Fatal(err)
	}
}

func script(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repository, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// run pipes a script into a shell, as `curl ... | sh` does.
func (m *machine) run(shell []string, text string, environment ...string) (string, error) {
	command := exec.Command(shell[0], append(shell[1:], "-s")...)
	command.Stdin = strings.NewReader(text)
	command.Env = slices.Concat(m.environment, []string{"PATH=" + m.tools}, environment)
	command.Dir = m.home
	said, err := command.CombinedOutput()
	return string(said), err
}

func (m *machine) installed() string { return filepath.Join(m.home, ".local", "bin", "oac") }

// nothingLeft fails when a temporary file or a half written program stays behind.
func (m *machine) nothingLeft(folder string) {
	m.t.Helper()
	for _, dir := range []string{m.temp, folder} {
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			m.t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.Name() != "oac" {
				m.t.Error("left behind:", filepath.Join(dir, entry.Name()))
			}
		}
	}
}

// shells are the POSIX shells of this machine that the script is run with.
func shells(t *testing.T) map[string][]string {
	t.Helper()
	found := map[string][]string{}
	for name, command := range map[string][]string{"sh": {"sh"}, "dash": {"dash"}, "bash": {"bash", "--posix"}, "busybox": {"busybox", "ash"}} {
		if path, err := exec.LookPath(command[0]); err == nil {
			found[name] = append([]string{path}, command[1:]...)
		} else {
			t.Log("not tried: there is no", name)
		}
	}
	return found
}

func posix(t *testing.T) []string {
	t.Helper()
	if path, err := exec.LookPath("dash"); err == nil {
		return []string{path}
	}
	return []string{need(t, "sh")}
}

func says(t *testing.T, said string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(said, want) {
			t.Errorf("misses %q in:\n%s", want, said)
		}
	}
}

func TestInstall_putsTheNewestReleaseInTheHomeFolder(t *testing.T) {
	served := published(t)
	for name, shell := range shells(t) {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, served)
			said, err := m.run(shell, script(t))
			if err != nil {
				t.Fatal(err, said)
			}
			bin := filepath.Dir(m.installed())
			says(t, said, "oac "+tag+" installed in "+m.installed(), bin+" is not on your PATH",
				`export PATH="`+bin+`:$PATH"`, "No Chromium or Chrome was found", "  oac init\n  oac open")
			version, err := exec.Command(m.installed(), "version").Output()
			if err != nil || strings.TrimSpace(string(version)) != tag {
				t.Error(string(version), err)
			}
			m.nothingLeft(bin)
		})
	}
}

func TestInstall_worksWithWget(t *testing.T) {
	served := published(t)
	for name, program := range map[string]string{"wget": "wget", "busybox": "busybox"} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, served, "wget", need(t, program))
			if said, err := m.run(posix(t), script(t)); err != nil {
				t.Fatal(err, said)
			}
		})
	}
}

func TestInstall_replacesWhatWasThereAndSaysNothingAboutAPathThatHasIt(t *testing.T) {
	m := newMachine(t, published(t))
	folder := filepath.Join(m.home, "my tools")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "oac"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.fake("chromium", "exit 0")
	said, err := m.run(posix(t), script(t), "OAC_BIN_DIR="+folder, "OAC_VERSION="+tag, "PATH="+folder+":"+m.tools)
	if err != nil {
		t.Fatal(err, said)
	}
	says(t, said, "installed in "+folder+"/oac", "Browser: "+filepath.Join(m.tools, "chromium"))
	if strings.Contains(said, "not on your PATH") {
		t.Error(said)
	}
	if data, err := os.ReadFile(filepath.Join(folder, "oac")); err != nil || !bytes.Equal(data, binary(t)) {
		t.Error("the old program stayed", err)
	}
	m.nothingLeft(folder)
}

func TestInstall_refusesWhatItCannotTrustOrFind(t *testing.T) {
	sums := "/releases/download/" + tag + "/SHA256SUMS"
	name := "oac_" + tag + "_" + host + ".tar.gz"
	tampered, unlisted, unsigned, none := published(t), published(t), published(t), published(t)
	tampered.files[sums] = []byte(strings.Repeat("0", 64) + "  " + name + "\n")
	unlisted.files[sums] = []byte(strings.Repeat("0", 64) + "  another.tar.gz\n")
	delete(unsigned.files, sums)
	none.latest = "/releases"
	for title, c := range map[string]struct {
		served  release
		env     []string
		message string
	}{
		"wrong checksum":  {served: tampered, message: "the checksum of " + name + " is wrong"},
		"not listed":      {served: unlisted, message: "SHA256SUMS does not list " + name},
		"no checksums":    {served: unsigned, message: "cannot be checked: nothing was installed"},
		"no release":      {served: none, message: "there is no published release"},
		"unknown version": {served: published(t), env: []string{"OAC_VERSION=v9.9.9"}, message: "/releases/download/v9.9.9/oac_v9.9.9_" + host},
		"not a version":   {served: published(t), env: []string{"OAC_VERSION=../x"}, message: "is not the name of a release"},
	} {
		t.Run(title, func(t *testing.T) {
			m := newMachine(t, c.served)
			said, err := m.run(posix(t), script(t), c.env...)
			if err == nil {
				t.Fatal(said)
			}
			says(t, said, "oac install: ", c.message)
			if _, err := os.Stat(m.installed()); err == nil {
				t.Error("something was installed")
			}
			m.nothingLeft(filepath.Dir(m.installed()))
		})
	}
}

func TestInstall_saysWhatItDoesNotRunOn(t *testing.T) {
	served := published(t)
	for message, uname := range map[string][2]string{
		"there is no release for SunOS":   {"SunOS", "x86_64"},
		"run this inside WSL":             {"MINGW64_NT-10.0", "x86_64"},
		"there is no release for riscv64": {"Linux", "riscv64"},
		// A Mac with Apple silicon answers as an Intel one under Rosetta.
		"for darwin_arm64": {"Darwin", "x86_64"},
	} {
		m := newMachine(t, served)
		m.fake("uname", fmt.Sprintf(`case $1 in -s) echo %s ;; *) echo %s ;; esac`, uname[0], uname[1]))
		m.fake("sysctl", "echo 1")
		said, err := m.run(posix(t), script(t))
		if err == nil && runtime.GOOS+"_"+runtime.GOARCH != "darwin_arm64" {
			t.Error(said)
		}
		says(t, said, message)
	}
}

func TestInstall_aDownloadCutShortRunsNothing(t *testing.T) {
	m := newMachine(t, published(t))
	text := script(t)
	// Up to the last word of the last line, which alone starts anything.
	for end := 0; end < strings.LastIndex(text, "\nmain ")+len("\nmain"); end += 97 {
		said, _ := m.run(posix(t), text[:end])
		if strings.Contains(said, "Downloading") {
			t.Fatalf("cut at %d it started:\n%s", end, said)
		}
	}
	if entries, err := os.ReadDir(m.home); err != nil || len(entries) != 0 {
		t.Error(entries, err)
	}
}

// The release names its archives, and the program its version, after what the Makefile says.
func TestVersion_ofATaggedReleaseIsItsTag(t *testing.T) {
	makefile, err := filepath.Abs(filepath.Join(repository, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	output := func(name string, args ...string) string {
		command := exec.Command(name, args...)
		command.Dir, command.Env = dir, environment
		said, err := command.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(said))
		}
		return strings.TrimSpace(string(said))
	}
	output("git", "init", "-q")
	output("git", "commit", "-q", "--allow-empty", "-m", "c")
	// A tag without a message, as `git tag v0.1.0` makes it.
	output("git", "tag", tag)
	if got := output("make", "-s", "-f", makefile, "--eval=said: ; @echo $(VERSION)", "said"); got != tag {
		t.Errorf("the version is %q", got)
	}
}
