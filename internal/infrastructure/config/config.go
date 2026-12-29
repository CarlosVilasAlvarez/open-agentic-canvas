// Package config reads what can be set from outside: flags and the OAC_ environment variables.
package config

import (
	"crypto/sha256"
	"encoding/binary"
	"path/filepath"
	"strconv"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const DesignDir = "design"

// PrivateDir is inside DesignDir.
const PrivateDir = ".oac"

// The server's port is taken from this range.
const (
	FirstPort = 4700
	Ports     = 1000
)

// Idle time of a server started on demand.
const AutoIdle = 30 * time.Minute

const codeConfig = "config.invalid"

const CodeNoProject = "project.missing"

type Config struct {
	// Empty searches from the current folder.
	Project string
	// Empty looks one up.
	Chromium string
	// 0 derives it from the project.
	Port int
}

func FromEnv(getenv func(string) string) (Config, error) {
	c := Config{Project: getenv("OAC_PROJECT"), Chromium: getenv("OAC_CHROMIUM")}
	if port := getenv("OAC_PORT"); port != "" {
		n, err := ParsePort("OAC_PORT", port)
		if err != nil {
			return Config{}, err
		}
		c.Port = n
	}
	return c, nil
}

func ParsePort(name, text string) (int, error) {
	const highest = 65535
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > highest {
		return 0, fault.Newf(fault.Invalid, codeConfig, "%s: %q is not a port", name, text).
			WithFix("Use a number from 1 to %d", highest)
	}
	return n, nil
}

func Root(named, dir string, isDir func(string) bool) (string, error) {
	if named != "" {
		root := absolute(named, dir)
		if !isDir(filepath.Join(root, DesignDir)) {
			return "", noProject(named + " has no design/ folder")
		}
		return root, nil
	}
	for at := filepath.Clean(dir); ; at = filepath.Dir(at) {
		if isDir(filepath.Join(at, DesignDir)) {
			return at, nil
		}
		if filepath.Dir(at) == at {
			return "", noProject("there is no design/ folder here or above")
		}
	}
}

func absolute(path, dir string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dir, path)
}

func noProject(message string) error {
	return fault.New(fault.NotFound, CodeNoProject, message, "Run `oac init` in the project folder, or name it with --project")
}

// ID identifies a project without telling where it is.
func ID(root string) string {
	sum := sha256.Sum256([]byte(root))
	const bytes = 8
	return strconv.FormatUint(binary.BigEndian.Uint64(sum[:bytes]), 16)
}

func PreferredPort(root string) int {
	sum := sha256.Sum256([]byte(root))
	return FirstPort + int(binary.BigEndian.Uint32(sum[:4])%Ports)
}
