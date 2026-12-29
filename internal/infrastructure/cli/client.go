package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
	httpapi "github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/http"
)

const (
	codeStart = "server.start"
	codeStop  = "server.stop"
	codeCall  = "server.unreachable"
	codeShell = "server.sandboxed"
	// codeRunning is also what the server itself says when there is one already.
	codeRunning = "server.running"
)

const (
	startLimit  = 10 * time.Second
	stopLimit   = 10 * time.Second
	leaveLimit  = time.Second
	healthLimit = 2 * time.Second
	claimLimit  = 5 * time.Second
	poll        = 25 * time.Millisecond
)

const logHint = "Read design/.oac/server.log"

// Client talks to the server of a project, starting one when there is none.
type Client struct {
	// Root finds the project each time, since it can be created while the client runs.
	Root    func() (string, error)
	Version string
	// Executable is the program to start as the server.
	Executable string
}

// Call does an operation and returns the body in the accepted form.
func (c *Client) Call(ctx context.Context, operation string, input json.RawMessage, accept string) ([]byte, error) {
	info, err := c.Ensure(ctx)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, info.URL()+"/api/"+operation, bytes.NewReader(input))
	if err != nil {
		return nil, fmt.Errorf("prepare the request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", accept)
	request.Header.Set("Authorization", "Bearer "+info.Token)
	status, body, err := send(request)
	if err != nil {
		return nil, fault.New(fault.Unavailable, codeCall, "the server stopped answering", logHint)
	}
	if status != http.StatusOK {
		return nil, faultOf(status, body)
	}
	return body, nil
}

func send(request *http.Request) (status int, body []byte, err error) {
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("call the server: %w", err)
	}
	body, err = io.ReadAll(response.Body)
	if err = errors.Join(err, response.Body.Close()); err != nil {
		return 0, nil, fmt.Errorf("read the answer: %w", err)
	}
	return response.StatusCode, body, nil
}

func faultOf(status int, body []byte) error {
	var failure httpapi.Failure
	if err := json.Unmarshal(body, &failure); err != nil || failure.Code == "" {
		return fault.New(fault.Unavailable, codeCall, fmt.Sprintf("the server answered %d", status), logHint)
	}
	return fault.New(httpapi.Kind(status), failure.Code, failure.Message, failure.Fix)
}

// healthy says whether the recorded server of the project answers.
func healthy(ctx context.Context, root string, info ServerInfo) bool {
	ctx, cancel := context.WithTimeout(ctx, healthLimit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL()+"/health", nil)
	if err != nil {
		return false
	}
	status, body, err := send(request)
	if err != nil || status != http.StatusOK {
		return false
	}
	var answer struct {
		PID     int    `json:"pid"`
		Project string `json:"project"`
	}
	return json.Unmarshal(body, &answer) == nil && answer.PID == info.PID && answer.Project == config.ID(root)
}

// Running returns the server of a project, if one answers.
func Running(ctx context.Context, root string) (ServerInfo, bool) {
	info, ok := readInfo(root)
	return info, ok && healthy(ctx, root, info)
}

// Ensure returns a healthy server of this version.
func (c *Client) Ensure(ctx context.Context) (ServerInfo, error) {
	root, err := c.Root()
	if err != nil {
		return ServerInfo{}, err
	}
	if info, ok := Running(ctx, root); ok && info.Version == c.Version {
		return info, nil
	}
	if err := mayListen(net.Listen); err != nil {
		return ServerInfo{}, err
	}
	unlock, err := lock(ctx, root)
	if err != nil {
		return ServerInfo{}, err
	}
	defer unlock()
	// Another client may have started it while this one waited.
	info, ok := Running(ctx, root)
	switch {
	case ok && info.Version == c.Version:
		return info, nil
	case ok:
		if err := terminate(ctx, root, info); err != nil {
			return ServerInfo{}, err
		}
	}
	return c.start(ctx, root)
}

// mayListen fails in a shell without network, as some agents give their commands. Neither starting a
// server nor reaching a running one can work there.
func mayListen(listen func(network, address string) (net.Listener, error)) error {
	listener, err := listen("tcp", "127.0.0.1:0")
	if errors.Is(err, os.ErrPermission) {
		return fault.New(fault.Unavailable, codeShell,
			"this shell is sandboxed: it may not connect to the canvas server on this computer",
			"Use the canvas tools over MCP. If you have none, ask the person to register the command `oac mcp` in your agent")
	}
	if err != nil {
		return fmt.Errorf("open a local connection: %w", err)
	}
	return listener.Close()
}

// lock keeps two clients from starting a server at once. The system drops it if the holder dies.
func lock(ctx context.Context, root string) (unlock func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, startLimit+stopLimit)
	defer cancel()
	return exclusive(ctx, root, "server.lock",
		fault.New(fault.Unavailable, codeStart, "another oac is still starting the server", "Try again"))
}

// Claim makes the caller the one server of a project until release, whatever its record says. It
// waits for a server that is stopping.
func Claim(ctx context.Context, root string) (release func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, claimLimit)
	defer cancel()
	return exclusive(ctx, root, "serve.lock", fault.New(fault.Conflict, codeRunning,
		"another server of this project is still running", "Use it, or end that process"))
}

// exclusive holds a lock of design/.oac, or says why it is busy.
func exclusive(ctx context.Context, root, name string, busy *fault.Error) (unlock func(), err error) {
	dir, err := owned(root)
	if err != nil {
		return nil, err
	}
	file, err := dir.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err = errors.Join(err, dir.Close()); err != nil {
		return nil, fmt.Errorf("open the lock: %w", err)
	}
	release := func() {
		// Closing drops the lock; there is nothing to do about a failure.
		_ = file.Close()
	}
	taken := until(ctx, func() bool { return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil })
	if !taken {
		release()
		return nil, busy
	}
	return release, nil
}

// until asks again and again until the answer is yes or the context ends.
func until(ctx context.Context, done func() bool) bool {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		if done() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

// openLog starts the log of a new server.
func openLog(root string) (log *os.File, err error) {
	dir, err := owned(root)
	if err != nil {
		return nil, err
	}
	log, err = dir.OpenFile("server.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err = errors.Join(err, dir.Close()); err != nil {
		return nil, fmt.Errorf("open the server log: %w", err)
	}
	return log, nil
}

// start runs a detached server, which leaves by itself when nobody uses it.
func (c *Client) start(ctx context.Context, root string) (ServerInfo, error) {
	log, err := openLog(root)
	if err != nil {
		return ServerInfo{}, err
	}
	// The child keeps its own handle on the log; a new session keeps a terminal's signals away.
	command := exec.Command(c.Executable, "--project", root, "serve", "--idle", config.AutoIdle.String())
	command.Stdout, command.Stderr, command.Dir = log, log, root
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = command.Start()
	if err = errors.Join(err, log.Close()); err != nil {
		return ServerInfo{}, fmt.Errorf("start the server: %w", err)
	}
	return awaitStart(ctx, root, command)
}

func awaitStart(ctx context.Context, root string, command *exec.Cmd) (ServerInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	exited := make(chan struct{})
	go func() {
		// The exit status says no more than the log does.
		_ = command.Wait()
		close(exited)
	}()
	var info ServerInfo
	var ok, gone bool
	until(ctx, func() bool {
		select {
		case <-exited:
			gone = true
			return true
		default:
		}
		info, ok = Running(ctx, root)
		return ok
	})
	if ok {
		return info, nil
	}
	if !gone {
		// Never leave a server behind that nobody will use.
		_ = command.Process.Kill()
		<-exited
	}
	message, fix := lastWords(root)
	return ServerInfo{}, fault.New(fault.Unavailable, codeStart, "the server did not start: "+message, fix)
}

// lastWords reads why a server ended from its log, where it reports errors like any command.
func lastWords(root string) (message, fix string) {
	data, err := os.ReadFile(private(root, "server.log"))
	text := strings.TrimSpace(string(data))
	if err != nil || text == "" {
		return "it said nothing", logHint
	}
	text, fix, ok := strings.Cut(text, "\nfix: ")
	if !ok {
		fix = logHint
	}
	message = text[strings.LastIndex(text, "\n")+1:]
	if _, after, ok := strings.Cut(message, ": "); ok {
		message = after
	}
	return message, fix
}

// Stop ends the server of the project and says whether there was one.
func (c *Client) Stop(ctx context.Context) (bool, error) {
	root, err := c.Root()
	if err != nil {
		return false, err
	}
	info, ok := Running(ctx, root)
	if !ok {
		return false, nil
	}
	return true, terminate(ctx, root, info)
}

// terminate asks a server, already known to be this project's, to leave and waits for it.
func terminate(ctx context.Context, root string, info ServerInfo) error {
	if err := syscall.Kill(info.PID, syscall.SIGTERM); err != nil {
		return fmt.Errorf("signal the server: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, stopLimit)
	defer cancel()
	// It removes its record as the last thing it does.
	gone := until(ctx, func() bool {
		current, ok := readInfo(root)
		return (!ok || current.PID != info.PID) && !healthy(ctx, root, info)
	})
	if !gone {
		message := fmt.Sprintf("the server (pid %d) did not stop", info.PID)
		return fault.New(fault.Unavailable, codeStop, message, "End that process")
	}
	// A zombie process never disappears, so this gives up after a while.
	leaving, done := context.WithTimeout(ctx, leaveLimit)
	defer done()
	until(leaving, func() bool { return errors.Is(syscall.Kill(info.PID, 0), syscall.ESRCH) })
	return nil
}
