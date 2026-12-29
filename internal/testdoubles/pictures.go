package testdoubles

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"sync"
)

type PictureStore struct {
	mutex sync.Mutex
	files map[string][]byte
}

func (s *PictureStore) save(path string, data []byte) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.files == nil {
		s.files = map[string][]byte{}
	}
	s.files[path] = data
}

func (s *PictureStore) Files() map[string][]byte {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return maps.Clone(s.files)
}

func (s *PictureStore) SaveShot(_ context.Context, name string, data []byte) (string, error) {
	path := "design/.oac/shots/" + name
	s.save(path, data)
	return path, nil
}

func (s *PictureStore) ReadProject(_ context.Context, path string) ([]byte, error) {
	data, ok := s.Files()[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

func (s *PictureStore) SaveProject(_ context.Context, path string, data []byte) error {
	s.save(path, data)
	return nil
}

func (s *PictureStore) LoadThumb(_ context.Context, hash string, width int) ([]byte, bool, error) {
	data, ok := s.Files()[fmt.Sprintf("thumbs/%s@%d", hash, width)]
	return data, ok, nil
}

func (s *PictureStore) SaveThumb(_ context.Context, hash string, width int, data []byte) error {
	s.save(fmt.Sprintf("thumbs/%s@%d", hash, width), data)
	return nil
}
