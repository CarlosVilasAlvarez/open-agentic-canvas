package disk

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// Journal is the history on disk. It implements workspace.Journal: revisions as JSON lines in
// log.jsonl and every content compressed once under objects/, named by its hash.
type Journal struct {
	// root is the private folder of the design: a link in the history cannot lead out of it.
	root   *os.Root
	report func(error)
}

const (
	history = "history"
	logFile = history + "/log.jsonl"
)

func object(hash string) string { return path.Join(history, "objects", hash[:2], hash) }

// Revisions implements workspace.Journal. A last line cut short by a crash is dropped from the
// file, so the next one does not continue it. A log damaged elsewhere is set aside, and the lines
// that can be read start a new one.
func (j *Journal) Revisions(context.Context) ([]workspace.Revision, error) {
	data, err := j.root.ReadFile(logFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the history log: %w", err)
	}
	revisions, good, err := parseLog(data)
	if err != nil {
		return j.salvage(data, err)
	}
	if good < len(data) {
		if err := j.truncate(int64(good)); err != nil {
			return nil, fmt.Errorf("repair the history log: %w", err)
		}
	}
	return revisions, nil
}

func (j *Journal) truncate(size int64) (err error) {
	file, err := j.root.OpenFile(logFile, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return file.Truncate(size)
}

// salvage keeps a damaged log under another name and writes the lines that can be read.
func (j *Journal) salvage(data []byte, damage error) ([]workspace.Revision, error) {
	var revisions []workspace.Revision
	var kept []byte
	for line := range bytes.Lines(data) {
		var revision workspace.Revision
		if bytes.HasSuffix(line, []byte("\n")) && json.Unmarshal(line, &revision) == nil {
			revisions = append(revisions, revision)
			kept = append(kept, line...)
		}
	}
	aside := fmt.Sprintf("%s/log.damaged-%d.jsonl", history, time.Now().UnixNano())
	if err := j.root.Rename(logFile, aside); err != nil {
		return nil, fmt.Errorf("set the damaged history log aside: %w", err)
	}
	if err := j.root.WriteFile(logFile, kept, 0o666); err != nil {
		return nil, fmt.Errorf("write the history log: %w", err)
	}
	j.report(fmt.Errorf("the history log was damaged and is kept as %s, with %d revisions carried over: %w",
		aside, len(revisions), damage))
	return revisions, nil
}

// parseLog returns the revisions and how many bytes of the log hold them.
func parseLog(data []byte) ([]workspace.Revision, int, error) {
	var revisions []workspace.Revision
	good := 0
	for good < len(data) {
		line, rest, complete := bytes.Cut(data[good:], []byte("\n"))
		var revision workspace.Revision
		err := json.Unmarshal(line, &revision)
		if !complete || err != nil && len(rest) == 0 {
			break
		}
		if err != nil {
			return nil, 0, fmt.Errorf("history log line %d: %w", len(revisions)+1, err)
		}
		revisions = append(revisions, revision)
		good += len(line) + 1
	}
	return revisions, good, nil
}

// Append implements workspace.Journal.
func (j *Journal) Append(_ context.Context, revision workspace.Revision, contents [][]byte) error {
	// Contents go first: a revision in the log must never refer to what is not kept.
	for _, data := range contents {
		if err := j.keep(data); err != nil {
			return fmt.Errorf("keep a version: %w", err)
		}
	}
	line, err := json.Marshal(revision)
	if err != nil {
		return fmt.Errorf("encode revision %d: %w", revision.Rev, err)
	}
	if err := j.appendLine(append(line, '\n')); err != nil {
		return fmt.Errorf("log revision %d: %w", revision.Rev, err)
	}
	return nil
}

func (j *Journal) appendLine(line []byte) (err error) {
	if err := j.root.MkdirAll(history, 0o777); err != nil {
		return err
	}
	file, err := j.root.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if _, err := file.Write(line); err != nil {
		return errors.Join(err, file.Truncate(info.Size()))
	}
	return nil
}

// keep stores a content once, whole or not at all.
func (j *Journal) keep(data []byte) (err error) {
	target := object(workspace.Hash(data))
	if _, err := j.root.Stat(target); err == nil {
		return nil
	}
	if err := j.root.MkdirAll(path.Dir(target), 0o777); err != nil {
		return err
	}
	name := path.Join(path.Dir(target), ".new-"+rand.Text())
	temporary, err := j.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, j.root.Remove(name))
		}
	}()
	compressed := gzip.NewWriter(temporary)
	_, err = compressed.Write(data)
	if err = errors.Join(err, compressed.Close(), temporary.Close()); err != nil {
		return err
	}
	return j.root.Rename(name, target)
}

// Content implements workspace.Journal.
func (j *Journal) Content(_ context.Context, hash string) (data []byte, err error) {
	// Only a hash may become part of a file name.
	if decoded, err := hex.DecodeString(hash); err != nil || len(decoded) != 16 {
		return nil, missingContent(hash)
	}
	file, err := j.root.Open(object(hash))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, missingContent(hash)
	}
	if err != nil {
		return nil, fmt.Errorf("open version %s: %w", hash, err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("read version %s: %w", hash, err)
	}
	if data, err = io.ReadAll(compressed); err != nil {
		return nil, fmt.Errorf("read version %s: %w", hash, err)
	}
	return data, nil
}

func missingContent(hash string) *fault.Error {
	return fault.Newf(fault.NotFound, "history.content", "the history does not keep the version %q", hash).
		WithFix("restore another revision: see the history")
}
