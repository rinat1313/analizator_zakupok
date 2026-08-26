package bootlog

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxFiles = 5

type Log struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	file *os.File
	dir  string
}

func Start(dir string) *Log {
	if strings.TrimSpace(dir) == "" {
		dir = "logs"
	}
	l := &Log{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("bootlog: mkdir %s: %v (memory only)", dir, err)
		return l
	}
	name := fmt.Sprintf("boot-%s.log", time.Now().UTC().Format("20060102-150405.000000000"))
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Printf("bootlog: open %s: %v (memory only)", path, err)
		return l
	}
	l.file = f
	rotate(dir, path)
	return l
}

func rotate(dir, keep string) {
	matches, err := filepath.Glob(filepath.Join(dir, "boot-*.log"))
	if err != nil {
		return
	}
	sort.Strings(matches)
	for len(matches) > maxFiles {
		victim := matches[0]
		if victim == keep {
			if len(matches) < 2 {
				return
			}
			victim = matches[1]
			matches = append(matches[:1], matches[2:]...)
		} else {
			matches = matches[1:]
		}
		_ = os.Remove(victim)
	}
}

func (l *Log) Printf(format string, args ...any) {
	if l == nil {
		log.Printf(format, args...)
		return
	}
	msg := fmt.Sprintf(format, args...)
	msg = strings.TrimRight(msg, "\n")
	line := time.Now().UTC().Format(time.RFC3339) + " " + msg + "\n"
	l.mu.Lock()
	l.buf.WriteString(line)
	if l.file != nil {
		_, _ = l.file.WriteString(line)
		_ = l.file.Sync()
	}
	l.mu.Unlock()
	log.Print(msg)
}

func (l *Log) Text() string {
	if l == nil {
		return "startup log is empty\n"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buf.Len() == 0 {
		return "startup log is empty\n"
	}
	return l.buf.String()
}
