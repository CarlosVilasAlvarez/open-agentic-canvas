package chromium

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

var binaryNames = []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"}

// flags make a quiet renderer that draws the same picture every time. The sandbox stays on.
var flags = []string{
	"--headless=new", "--remote-debugging-pipe", "--no-first-run", "--no-default-browser-check",
	"--no-startup-window", "--disable-extensions", "--disable-background-networking", "--disable-sync",
	"--disable-component-update", "--disable-breakpad", "--disable-crash-reporter",
	"--disable-features=Translate,MediaRouter,OptimizationHints", "--metrics-recording-only",
	"--password-store=basic", "--use-mock-keychain", "--mute-audio", "--hide-scrollbars",
	"--force-color-profile=srgb", "--disable-lcd-text", "--font-render-hinting=none", "--disable-gpu",
	// Every tab has to keep drawing while it is not the one in front.
	"--disable-renderer-backgrounding", "--disable-backgrounding-occluded-windows",
	"--disable-background-timer-throttling", "--disable-ipc-flooding-protection",
}

const (
	stderrKept = 4 << 10
	waitDelay  = 2 * time.Second
)

// Find resolves the Chromium to run: the given one, or the first known name on PATH.
func Find(binary string) (string, error) {
	names := append(slices.Clone(binaryNames), installed()...)
	if binary != "" {
		names = []string{binary}
	}
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fault.New(fault.Unavailable, "browser.missing", "no Chromium or Chrome was found, and oac draws and checks with it",
		"Install one on the computer where oac runs, or set OAC_CHROMIUM to its executable. A server that is running needs `oac stop` to see the change")
}

// tail keeps the last bytes written to it.
type tail struct {
	mu   sync.Mutex
	kept []byte
}

// Write implements io.Writer.
func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kept = append(t.kept, p...)
	if extra := len(t.kept) - stderrKept; extra > 0 {
		t.kept = t.kept[extra:]
	}
	return len(p), nil
}

var (
	logPrefix    = regexp.MustCompile(`^\[[^\]]*\]\s*`)
	absolutePath = regexp.MustCompile(`(?:/[\w.+-]+)*/([\w.+-]+)`)
)

// summary is the last three lines, without log prefixes and directories.
func (t *tail) summary() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var lines []string
	for line := range strings.SplitSeq(string(t.kept), "\n") {
		line = absolutePath.ReplaceAllString(logPrefix.ReplaceAllString(strings.TrimSpace(line), ""), "$1")
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines[max(0, len(lines)-3):], "; ")
}

// process is one running Chromium with the two pipes that drive it.
type process struct {
	cmd      *exec.Cmd
	commands *os.File // we write, Chromium reads on descriptor 3
	replies  *os.File // Chromium writes on descriptor 4, we read
	stderr   tail
	exited   chan struct{}
	// temporary is the user data dir to remove at the end, empty when the caller owns it.
	temporary string
}

// startProcess launches Chromium in its own process group, which does not outlive this one.
func startProcess(binary, userDataDir string) (*process, error) {
	p := &process{exited: make(chan struct{})}
	if userDataDir == "" {
		dir, err := os.MkdirTemp("", "oac-chromium-*")
		if err != nil {
			return nil, fmt.Errorf("chromium: create the user data dir: %w", err)
		}
		userDataDir, p.temporary = dir, dir
	}
	if err := p.start(binary, filepath.Clean(userDataDir)); err != nil {
		p.removeTemporary()
		return nil, err
	}
	return p, nil
}

func (p *process) start(binary, userDataDir string) error {
	commandsRead, commandsWrite, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("chromium: create the command pipe: %w", err)
	}
	repliesRead, repliesWrite, err := os.Pipe()
	if err != nil {
		return errors.Join(fmt.Errorf("chromium: create the reply pipe: %w", err), commandsRead.Close(), commandsWrite.Close())
	}
	p.commands, p.replies = commandsWrite, repliesRead
	p.cmd = exec.Command(binary, append([]string{"--user-data-dir=" + userDataDir}, flags...)...)
	p.cmd.ExtraFiles = []*os.File{commandsRead, repliesWrite}
	p.cmd.Stderr = &p.stderr
	p.cmd.WaitDelay = waitDelay
	p.cmd.SysProcAttr = childAttributes()
	started := make(chan error)
	go p.run(started)
	err = <-started
	// The child has its own copies; keeping ours would hide its death from the reader.
	closed := errors.Join(commandsRead.Close(), repliesWrite.Close())
	if err != nil {
		p.closePipes()
		return startFault(err.Error())
	}
	if closed != nil {
		p.stop()
		return fmt.Errorf("chromium: close the child's ends of the pipes: %w", closed)
	}
	return nil
}

// run starts and reaps the process. Linux ends it when the thread that started it ends, so the
// thread is kept for as long as Chromium lives.
func (p *process) run(started chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := p.cmd.Start()
	started <- err
	if err != nil {
		return
	}
	// How it ended does not matter: whoever was talking to it sees the pipe close.
	_ = p.cmd.Wait()
	p.killGroup()
	p.closePipes()
	close(p.exited)
}

func (p *process) killGroup() {
	// The only failure is that nothing is left to kill.
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
}

func (p *process) closePipes() {
	// Closing twice is expected: the death of the process and stop both do it.
	_ = p.commands.Close()
	_ = p.replies.Close()
}

// stop kills the whole group, waits for it and removes the temporary user data dir.
func (p *process) stop() {
	select {
	case <-p.exited:
	default:
		p.killGroup()
		<-p.exited
	}
	p.removeTemporary()
}

// removeTemporary insists: helpers of a killed Chromium may still be writing for a moment.
func (p *process) removeTemporary() {
	if p.temporary == "" {
		return
	}
	for range 50 {
		if os.RemoveAll(p.temporary) == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// failure explains why a process that never answered could not be used.
func (p *process) failure(ctx context.Context, cause error) error {
	p.stop()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if said := p.stderr.summary(); said != "" {
		return startFault(said)
	}
	return startFault(cause.Error())
}

func startFault(reason string) error {
	fix := "run chromium --headless=new about:blank to see why it does not start"
	if strings.Contains(strings.ToLower(reason), "sandbox") {
		fix = "allow Chromium's sandbox (unprivileged user namespaces) and do not run as root"
	}
	return fault.New(fault.Unavailable, "browser.start", "Chromium could not start: "+absolutePath.ReplaceAllString(reason, "$1"), fix)
}
