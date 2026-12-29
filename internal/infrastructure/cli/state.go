package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/disk"
)

// ServerInfo is design/.oac/server.json: where the running server of a project is.
type ServerInfo struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port"`
	Version string `json:"version"`
	// Token is what the operations ask for. The record is only its owner's to read.
	Token string `json:"token"`
}

// URL is the address of the server.
func (i ServerInfo) URL() string { return fmt.Sprintf("http://127.0.0.1:%d", i.Port) }

// private returns a path inside design/.oac, to read it. Writing goes through owned.
func private(root, name string) string {
	return filepath.Join(root, config.DesignDir, ".oac", name)
}

// owned opens design/.oac to write there, without following links out of it.
func owned(root string) (*os.Root, error) { return disk.Private(filepath.Join(root, config.DesignDir)) }

// readInfo says false when there is no readable record of a server.
func readInfo(root string) (ServerInfo, bool) {
	data, err := os.ReadFile(private(root, "server.json"))
	if err != nil {
		return ServerInfo{}, false
	}
	var info ServerInfo
	return info, json.Unmarshal(data, &info) == nil && info.Port > 0
}

// WriteInfo records the running server, all at once.
func WriteInfo(root string, info ServerInfo) (err error) {
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("encode the server record: %w", err)
	}
	dir, err := owned(root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	const temporary = "server.json.new"
	// A new file takes the mode asked for, which one left behind might not have.
	if err := dir.Remove(temporary); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("write the server record: %w", err)
	}
	if err := dir.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("write the server record: %w", err)
	}
	if err := dir.Rename(temporary, "server.json"); err != nil {
		return fmt.Errorf("save the server record: %w", err)
	}
	return nil
}

// RemoveInfo forgets the server, unless the record is of another process.
func RemoveInfo(root string, pid int) (err error) {
	info, ok := readInfo(root)
	if !ok || info.PID != pid {
		return nil
	}
	dir, err := owned(root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	if err := dir.Remove("server.json"); err != nil {
		return fmt.Errorf("remove the server record: %w", err)
	}
	return nil
}
