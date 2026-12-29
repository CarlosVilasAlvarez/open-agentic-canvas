// Package testkit is what the integration and performance tests share.
package testkit

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	command    = "github.com/carlosvilasalvarez/open-agentic-canvas/cmd/oac"
	buildLimit = 2 * time.Minute
	runLimit   = 90 * time.Second
)

func Main(m *testing.M, binary *string) { os.Exit(runWithBinary(m, binary)) }

func runWithBinary(m *testing.M, binary *string) int {
	dir, err := os.MkdirTemp("", "oac-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	*binary = filepath.Join(dir, "oac")
	if err := build(*binary); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

func Build(t testing.TB, flags ...string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "oac")
	if err := build(binary, flags...); err != nil {
		t.Fatal(err)
	}
	return binary
}

func build(binary string, flags ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), buildLimit)
	defer cancel()
	args := slices.Concat([]string{"build", "-o", binary}, flags, []string{command})
	if out, err := exec.CommandContext(ctx, "go", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("build: %w\n%s", err, out)
	}
	return nil
}

type Project struct {
	T            testing.TB
	Binary, Root string
}

func (p Project) Run(args ...string) string {
	p.T.Helper()
	// Not the context of the test: it has ended when a cleanup stops the server.
	ctx, cancel := context.WithTimeout(context.Background(), runLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.Binary, append([]string{"--project", p.Root}, args...)...)
	cmd.WaitDelay = time.Second
	var out, problems strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &problems
	if err := cmd.Run(); err != nil {
		p.T.Errorf("oac %s: %v\n%s%s", strings.Join(args, " "), err, out.String(), problems.String())
	}
	return out.String()
}
