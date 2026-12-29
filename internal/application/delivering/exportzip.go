package delivering

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"strings"
)

// private is what of the design folder is never handed out.
const private = ".oac/"

// zip packs the design folder and the exported pages.
func (s *Service) zip(ctx context.Context, job Job) (Produced, error) {
	pages, err := s.html(ctx, job)
	if err != nil {
		return Produced{}, err
	}
	var packed bytes.Buffer
	archive := zip.NewWriter(&packed)
	files, err := s.designFiles(ctx)
	if err != nil {
		return Produced{}, err
	}
	for _, page := range pages.Files {
		files = append(files, Content{"html/" + page.name, page.data})
	}
	for _, file := range files {
		if err := pack(archive, file); err != nil {
			return Produced{}, err
		}
	}
	if err := archive.Close(); err != nil {
		return Produced{}, fmt.Errorf("close the archive: %w", err)
	}
	return Produced{[]Content{{"design.zip", packed.Bytes()}}, pages.Notes}, nil
}

// designFiles reads what of the design folder is handed out.
func (s *Service) designFiles(ctx context.Context) ([]Content, error) {
	var files []Content
	for _, path := range s.deps.Workspace.Snapshot().Paths("") {
		if strings.HasPrefix(path, private) {
			continue
		}
		file, ok, err := s.deps.Workspace.ReadFile(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		if ok {
			files = append(files, Content{"design/" + path, file.Data})
		}
	}
	return files, nil
}

func pack(archive *zip.Writer, file Content) error {
	w, err := archive.Create(file.name)
	if err == nil {
		_, err = w.Write(file.data)
	}
	if err != nil {
		return fmt.Errorf("pack %s: %w", file.name, err)
	}
	return nil
}
