package csipaus

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type JSONFileCache[T any] struct {
	path string
}

func NewJSONFileCache[T any](path string) *JSONFileCache[T] {
	return &JSONFileCache[T]{path: path}
}

func NewNamedJSONFileCache[T any](dir string, name string) *JSONFileCache[T] {
	return NewJSONFileCache[T](filepath.Join(dir, "cache_"+name+".json"))
}

func (c *JSONFileCache[T]) Get() (T, bool, error) {
	var zero T
	if c == nil || c.path == "" {
		return zero, false, nil
	}
	data, err := os.ReadFile(c.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return zero, false, nil
		}
		return zero, false, err
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return zero, false, err
	}
	return value, true, nil
}

func (c *JSONFileCache[T]) Set(value T) error {
	if c == nil || c.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(c.path), "."+strings.TrimSuffix(filepath.Base(c.path), filepath.Ext(c.path))+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, c.path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
