package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/config"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/disk"
)

// ServerInfo is the content of design/.oac/server.json.
type ServerInfo struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port"`
	Version string `json:"version"`
	// Operations require it; only the owner may read the record.
	Token string `json:"token"`
}

func (i ServerInfo) URL() string { return fmt.Sprintf("http://127.0.0.1:%d", i.Port) }

// For reading only: writes go through owned, which follows no link out of the folder.
func private(root, name string) string {
	return filepath.Join(root, config.DesignDir, config.PrivateDir, name)
}

func owned(root string) (*os.Root, error) { return disk.Private(filepath.Join(root, config.DesignDir)) }

func readInfo(root string) (ServerInfo, bool) {
	data, err := os.ReadFile(private(root, "server.json"))
	if err != nil {
		return ServerInfo{}, false
	}
	var info ServerInfo
	return info, json.Unmarshal(data, &info) == nil && info.Port > 0
}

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
