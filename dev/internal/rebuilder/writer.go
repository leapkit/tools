package rebuilder

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MaxServiceNameLen will receive the max length of the command name.
// This will be used to calculate the trailing spaces.
var maxServiceNameLen int

var colors = []string{
	"\033[92m", // Green
	"\033[93m", // Yellow
	"\033[94m", // Blue
	"\033[95m", // Magenta
	"\033[96m", // Cyan
}

const (
	endColor = "\033[0m"
	dimColor = "\033[90m"
)

type customWriter struct {
	mu     sync.Mutex
	writer io.Writer
	prefix string
	color  string
}

// Write is the implementation of io.Writer interface for leapkit
// It writes the logs to the console with the following format:
//
// 2006-01-02 15:04:05 prefix | string(p)
func (cw *customWriter) Write(p []byte) (int, error) {
	cw.mu.Lock()
	defer cw.mu.Unlock()

	timestamp := time.Now().Format(time.DateTime)
	trailingSpaces := strings.Repeat(" ", max(maxServiceNameLen-len(cw.prefix), 0)+1)

	remaining := p
	for len(remaining) > 0 {
		var rawLine []byte
		if idx := bytes.IndexByte(remaining, '\n'); idx >= 0 {
			rawLine = remaining[:idx]
			remaining = remaining[idx+1:]
		} else {
			rawLine = remaining
			remaining = nil
		}

		rawLine = bytes.TrimSuffix(rawLine, []byte("\r"))
		text := formatLogLine(string(rawLine))

		line := fmt.Sprintf("%s%s %s%s|%s %s\n",
			cw.color,
			timestamp,
			cw.prefix,
			trailingSpaces,
			endColor,
			text,
		)

		if _, err := cw.writer.Write([]byte(line)); err != nil {
			return 0, err
		}
	}

	return len(p), nil
}

func wrap(writer io.Writer, e entry) io.Writer {
	return &customWriter{
		writer: writer,
		prefix: e.Name,
		color:  colors[e.ID%len(colors)],
	}
}

// formatLogLine detects slog-style JSON log records and formats them for
// readable terminal output. Non-JSON lines and JSON objects without standard
// slog fields ("level" and "msg") are returned unchanged.
func formatLogLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return line
	}

	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()

	var record map[string]any
	if err := dec.Decode(&record); err != nil {
		return line
	}

	level, hasLevel := record["level"].(string)
	msg, hasMsg := record["msg"].(string)
	if !hasLevel || !hasMsg {
		return line
	}

	var b strings.Builder
	b.WriteString(formatLevel(level))

	consumed := map[string]bool{
		"time":  true,
		"level": true,
		"msg":   true,
	}

	// Compact format for HTTP request logs emitted by leapkit/core server middleware.
	if msg == "" && isHTTPRequestLog(record) {
		method, _ := record["method"].(string)
		url, _ := record["url"].(string)
		status, _ := parseInt(record["status"])

		b.WriteByte(' ')
		b.WriteString(method)
		b.WriteByte(' ')
		b.WriteString(url)
		b.WriteByte(' ')
		b.WriteString(formatStatus(status))

		consumed["method"] = true
		consumed["url"] = true
		consumed["status"] = true

		if took, ok := parseInt(record["took"]); ok {
			b.WriteByte(' ')
			b.WriteString(dimColor)
			b.WriteString(formatDuration(time.Duration(took)))
			b.WriteString(endColor)
			consumed["took"] = true
		}
	} else if msg != "" {
		b.WriteByte(' ')
		b.WriteString(msg)
	}

	keys := make([]string, 0, len(record))
	for k := range record {
		if !consumed[k] {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)

	for _, k := range keys {
		b.WriteByte(' ')
		b.WriteString(dimColor)
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(endColor)
		b.WriteString(formatValue(record[k]))
	}

	return b.String()
}

func isHTTPRequestLog(record map[string]any) bool {
	_, hasMethod := record["method"].(string)
	_, hasURL := record["url"].(string)
	_, hasStatus := parseInt(record["status"])
	return hasMethod && hasURL && hasStatus
}

func parseInt(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	if err != nil {
		return 0, false
	}
	return i, true
}

func formatLevel(level string) string {
	upper := strings.ToUpper(level)
	padded := fmt.Sprintf("%-5s", upper)
	switch {
	case strings.HasPrefix(upper, "DEBUG"):
		return dimColor + padded + endColor
	case strings.HasPrefix(upper, "INFO"):
		return "\033[36m" + padded + endColor
	case strings.HasPrefix(upper, "WARN"):
		return "\033[33m" + padded + endColor
	case strings.HasPrefix(upper, "ERROR"):
		return "\033[31m" + padded + endColor
	default:
		return padded
	}
}

func formatStatus(status int64) string {
	s := strconv.FormatInt(status, 10)
	switch {
	case status >= 500:
		return "\033[31m" + s + endColor
	case status >= 400:
		return "\033[33m" + s + endColor
	case status >= 300:
		return "\033[36m" + s + endColor
	case status >= 200:
		return "\033[32m" + s + endColor
	default:
		return s
	}
}

func formatDuration(d time.Duration) string {
	switch {
	case d >= time.Second:
		return d.Round(time.Millisecond).String()
	case d >= time.Millisecond:
		return d.Round(10 * time.Microsecond).String()
	case d >= time.Microsecond:
		return d.Round(time.Microsecond).String()
	default:
		return d.String()
	}
}

func formatValue(v any) string {
	switch val := v.(type) {
	case string:
		if val == "" || strings.ContainsAny(val, " \t\n\"") {
			return strconv.Quote(val)
		}
		return val
	case json.Number:
		return val.String()
	case bool:
		return strconv.FormatBool(val)
	case nil:
		return "null"
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprint(val)
		}
		return string(b)
	}
}
