package devlog

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

type queryCtxKey struct{}

type queryTrace struct {
	start  time.Time
	sql    string
	args   []any
	caller string
}

type PgxTracer struct {
	logger *Logger
}

func (l *Logger) PgxTracer() *PgxTracer {
	return &PgxTracer{logger: l}
}

func (t *PgxTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, queryCtxKey{}, queryTrace{
		start:  time.Now(),
		sql:    cleanSQL(data.SQL),
		args:   data.Args,
		caller: resolveCaller(),
	})
}

func (t *PgxTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	tr, ok := ctx.Value(queryCtxKey{}).(queryTrace)
	if !ok {
		return
	}

	dur := time.Since(tr.start)
	ms := float64(dur.Microseconds()) / 1000.0
	tag := classifySQL(tr.sql)
	label := fmt.Sprintf("  %s (%s)", tag, formatMs(ms))

	sqlColor := ansiBlue
	labelColor := ansiCyan
	switch {
	case data.Err != nil || dur >= t.logger.slowLimit:
		sqlColor = ansiRed
		labelColor = ansiRed
	case strings.HasSuffix(tag, " Create"):
		sqlColor = ansiGreen
		labelColor = ansiGreen
	case strings.HasSuffix(tag, " Update"):
		sqlColor = ansiOrange
		labelColor = ansiOrange
	}

	argsPart := ""
	if len(tr.args) > 0 {
		argsPart = fmt.Sprintf("  args=%v", tr.args)
	}
	errPart := ""
	if data.Err != nil {
		errPart = fmt.Sprintf("  err=%v", data.Err)
	}

	t.logger.printf("%s  %s%s%s\n",
		t.logger.colorize(labelColor, label),
		t.logger.colorize(sqlColor, tr.sql),
		argsPart,
		errPart,
	)
	if tr.caller != "" {
		t.logger.printf("  ↳ %s\n", tr.caller)
	}
}

func resolveCaller() string {
	var pcs [16]uintptr
	n := runtime.Callers(2, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		file := filepath.ToSlash(frame.File)
		if !shouldSkipCaller(file, frame.Function) {
			return fmt.Sprintf("%s:%d:in '%s'", trimAppPath(file), frame.Line, trimFuncName(frame.Function))
		}
		if !more {
			break
		}
	}
	return ""
}

func shouldSkipCaller(file, fn string) bool {
	if strings.HasSuffix(file, "/pkg/devlog/pgx.go") ||
		strings.Contains(file, "/github.com/jackc/pgx/") ||
		strings.Contains(file, "/store/gen/") ||
		strings.HasPrefix(fn, "runtime.") {
		return true
	}
	return false
}

func trimAppPath(file string) string {
	for _, marker := range []string{"/internal/", "/cmd/", "/pkg/"} {
		if idx := strings.Index(file, marker); idx >= 0 {
			return file[idx+1:]
		}
	}
	return filepath.Base(file)
}

func trimFuncName(fn string) string {
	if idx := strings.LastIndex(fn, "/"); idx >= 0 {
		return fn[idx+1:]
	}
	return fn
}

func cleanSQL(raw string) string {
	lines := strings.Split(raw, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		kept = append(kept, trimmed)
	}
	if len(kept) == 0 {
		return strings.Join(strings.Fields(raw), " ")
	}
	return strings.Join(strings.Fields(strings.Join(kept, " ")), " ")
}

var (
	reSelectFrom = regexp.MustCompile(`(?i)\bFROM\s+"?([a-zA-Z0-9_]+)"?`)
	reInsertInto = regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+"?([a-zA-Z0-9_]+)"?`)
	reUpdateTbl  = regexp.MustCompile(`(?i)\bUPDATE\s+"?([a-zA-Z0-9_]+)"?`)
	reDeleteFrom = regexp.MustCompile(`(?i)\bDELETE\s+FROM\s+"?([a-zA-Z0-9_]+)"?`)
)

func classifySQL(sql string) string {
	upper := strings.ToUpper(strings.TrimSpace(sql))
	var action, table string

	switch {
	case strings.HasPrefix(upper, "SELECT"):
		if strings.Contains(upper, "COUNT(") {
			action = "Count"
		} else {
			action = "Load"
		}
		if m := reSelectFrom.FindStringSubmatch(sql); len(m) > 1 {
			table = m[1]
		}
	case strings.HasPrefix(upper, "INSERT"):
		action = "Create"
		if m := reInsertInto.FindStringSubmatch(sql); len(m) > 1 {
			table = m[1]
		}
	case strings.HasPrefix(upper, "UPDATE"):
		action = "Update"
		if m := reUpdateTbl.FindStringSubmatch(sql); len(m) > 1 {
			table = m[1]
		}
	case strings.HasPrefix(upper, "DELETE"):
		action = "Destroy"
		if m := reDeleteFrom.FindStringSubmatch(sql); len(m) > 1 {
			table = m[1]
		}
	default:
		return "SQL"
	}

	if table == "" {
		return "SQL " + action
	}
	return tableToModelName(table) + " " + action
}

func tableToModelName(table string) string {
	parts := strings.Split(strings.ToLower(table), "_")
	if len(parts) == 0 {
		return "SQL"
	}
	last := singularize(parts[len(parts)-1])
	parts[len(parts)-1] = last

	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	return b.String()
}

func singularize(word string) string {
	switch {
	case len(word) > 3 && strings.HasSuffix(word, "ies"):
		return word[:len(word)-3] + "y"
	case len(word) > 3 && (strings.HasSuffix(word, "ses") || strings.HasSuffix(word, "xes") || strings.HasSuffix(word, "zes") || strings.HasSuffix(word, "ches") || strings.HasSuffix(word, "shes")):
		return word[:len(word)-2]
	case len(word) > 1 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss"):
		return word[:len(word)-1]
	default:
		return word
	}
}

func formatMs(ms float64) string {
	return fmt.Sprintf("%.1fms", ms)
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
