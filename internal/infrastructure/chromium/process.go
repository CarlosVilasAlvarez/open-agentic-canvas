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
)

var binaryNames = []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"}

// Quiet and deterministic rendering. The sandbox stays on.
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
	return "", missing(binary)
}

type tail struct {
	mu   sync.Mutex
	kept []byte
}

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
	absolutePath = regexp.MustCompile(`(^|\s)(?:/[\w.+-]+)*/([\w.+-]+)`)
)

func (t *tail) text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.kept)
}

func (t *tail) summary() string {
	var lines []string
	for line := range strings.SplitSeq(t.text(), "\n") {
		line = absolutePath.ReplaceAllString(logPrefix.ReplaceAllString(strings.TrimSpace(line), ""), "$1$2")
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines[max(0, len(lines)-3):], "; ")
}

type process struct {
	cmd      *exec.Cmd
	commands *os.File // we write, Chromium reads on descriptor 3
	replies  *os.File // Chromium writes on descriptor 4, we read
	stderr   tail
	exited   chan struct{}
	// Removed at the end; empty when the caller owns the user data dir.
	temporary string
}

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
		return startFault(binary, "", err.Error())
	}
	if closed != nil {
		p.stop()
		return fmt.Errorf("chromium: close the child's ends of the pipes: %w", closed)
	}
	return nil
}

// Linux's Pdeathsig fires when the starting thread ends, so this goroutine stays locked to it.
func (p *process) run(started chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := p.cmd.Start()
	started <- err
	if err != nil {
		return
	}
	// How it ended does not matter: whoever talks to it sees the pipe close.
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
	// There is nothing to do about a failed close.
	_ = p.commands.Close()
	_ = p.replies.Close()
}

func (p *process) stop() {
	select {
	case <-p.exited:
	default:
		p.killGroup()
		<-p.exited
	}
	p.removeTemporary()
}

// Retries: helpers of a killed Chromium may still be writing for a moment.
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

func (p *process) failure(ctx context.Context, cause error) error {
	p.stop()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	ending := p.stderr.summary()
	switch {
	case ending != "":
	case errors.Is(cause, context.DeadlineExceeded):
		ending = "it did not answer"
	default:
		ending = "it ended without saying why"
	}
	return startFault(p.cmd.Path, p.stderr.text(), ending)
}
