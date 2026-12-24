package devlog

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiCyan   = "\033[36m"
	ansiBlue   = "\033[34m"
	ansiGreen  = "\033[32m"
	ansiOrange = "\033[38;5;208m"
	ansiYellow = "\033[33m"
	ansiRed    = "\033[31m"
)

type Config struct {
	Out            io.Writer
	LogFilePath    string
	SlowQueryLimit time.Duration
	RedactKeys     []string
	SkipPaths      []string
	NoColor        bool
}

type Logger struct {
	mu          sync.Mutex
	out         io.Writer
	slowLimit   time.Duration
	redactKeys  map[string]struct{}
	skipPaths   map[string]struct{}
	noColor     bool
	maxBodySize int64
}

func New(cfg Config) (*Logger, func() error) {
	out := cfg.Out
	if out == nil {
		out = os.Stdout
	}

	var file *os.File
	if cfg.LogFilePath != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.LogFilePath), 0o755); err == nil {
			if f, err := os.OpenFile(cfg.LogFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				file = f
				out = io.MultiWriter(out, f)
			}
		}
	}

	slowLimit := cfg.SlowQueryLimit
	if slowLimit <= 0 {
		slowLimit = 100 * time.Millisecond
	}

	redact := make(map[string]struct{}, len(cfg.RedactKeys))
	for _, k := range cfg.RedactKeys {
		redact[strings.ToLower(strings.TrimSpace(k))] = struct{}{}
	}

	skip := make(map[string]struct{}, len(cfg.SkipPaths))
	for _, p := range cfg.SkipPaths {
		skip[p] = struct{}{}
	}

	closeFn := func() error {
		if file != nil {
			return file.Close()
		}
		return nil
	}

	return &Logger{
		out:         out,
		slowLimit:   slowLimit,
		redactKeys:  redact,
		skipPaths:   skip,
		noColor:     cfg.NoColor,
		maxBodySize: 8 << 10,
	}, closeFn
}

func (l *Logger) printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = fmt.Fprintf(l.out, format, args...)
}

func (l *Logger) colorize(color, text string) string {
	if l.noColor {
		return text
	}
	return ansiBold + color + text + ansiReset
}
