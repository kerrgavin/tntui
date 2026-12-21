package store

import (
	"bytes"
	"io"
	"os"
)

type ioWriter = io.Writer

// tempFile is the temporary file a save writes; a variable so tests can
// make writes fail partway.
type tempFile interface {
	io.Writer
	Name() string
	Sync() error
	Close() error
}

var createTemp = func(dir string) (tempFile, error) { return os.CreateTemp(dir, ".pack-*") }

func bytesReaderAt(b []byte) io.ReaderAt { return bytes.NewReader(b) }

// copyFile copies from to to, through a temporary file, so to is never
// half written.
func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	tmp := to + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}
