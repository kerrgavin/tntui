package pack

import (
	"os"
	"slices"
	"sync"
)

// maxOpenFiles bounds how many pack files are open at once.
//
// Linux gives a process room for 64 file descriptors and grows the table
// when more are open. In a multi-threaded process (every Go program) the
// growth waits for an RCU grace period: 20–35 ms under WSL2, measured in
// T41. Keeping every pack open (110+) paid that on each launch; with packs
// closed after loading and reopened on demand, the process stays well
// under 64.
const maxOpenFiles = 16

// openFiles is the LRU of lazily opened pack files, most recent last. Its
// mutex also guards every lazyFile's f and closed.
var openFiles struct {
	mu  sync.Mutex
	lru []*lazyFile
}

// lazyFile is a pack file opened on first read and closed again when
// others need the slot.
type lazyFile struct {
	path   string
	f      *os.File
	closed bool
}

// ReadAt reads from the file, opening it if needed. Reads are serialised;
// after loading, the only reads are body blocks for the entity on screen.
func (l *lazyFile) ReadAt(b []byte, off int64) (int, error) {
	openFiles.mu.Lock()
	defer openFiles.mu.Unlock()
	if l.closed {
		return 0, os.ErrClosed
	}
	if l.f == nil {
		f, err := os.Open(l.path)
		if err != nil {
			return 0, err
		}
		l.f = f
		if len(openFiles.lru) >= maxOpenFiles {
			old := openFiles.lru[0]
			old.f.Close()
			old.f = nil
			openFiles.lru = openFiles.lru[1:]
		}
	} else if i := slices.Index(openFiles.lru, l); i >= 0 {
		openFiles.lru = slices.Delete(openFiles.lru, i, i+1)
	}
	openFiles.lru = append(openFiles.lru, l)
	return l.f.ReadAt(b, off)
}

// Close closes the file for good.
func (l *lazyFile) Close() error {
	openFiles.mu.Lock()
	defer openFiles.mu.Unlock()
	l.closed = true
	if l.f == nil {
		return nil
	}
	if i := slices.Index(openFiles.lru, l); i >= 0 {
		openFiles.lru = slices.Delete(openFiles.lru, i, i+1)
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// openCount is the number of lazily opened files now open (for tests).
func openCount() int {
	openFiles.mu.Lock()
	defer openFiles.mu.Unlock()
	return len(openFiles.lru)
}
