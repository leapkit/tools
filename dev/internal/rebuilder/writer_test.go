package rebuilder

import (
	"bytes"
	"strings"
	"testing"
)

func TestFormatLogLine(t *testing.T) {
	t.Run("standard slog JSON log", func(t *testing.T) {
		in := `{"time":"2026-12-30T20:55:00Z","level":"INFO","msg":"server started","addr":"0.0.0.0:3000"}`
		got := formatLogLine(in)

		if !strings.Contains(got, "INFO ") {
			t.Errorf("expected INFO level, got %q", got)
		}
		if !strings.Contains(got, "server started") {
			t.Errorf("expected message, got %q", got)
		}
		if !strings.Contains(got, "addr=") || !strings.Contains(got, "0.0.0.0:3000") {
			t.Errorf("expected addr attribute, got %q", got)
		}
		if strings.Contains(got, "2026-12-30T20:55:00Z") {
			t.Errorf("expected redundant time field to be omitted, got %q", got)
		}
	})

	t.Run("HTTP request slog JSON log", func(t *testing.T) {
		in := `{"time":"2026-12-30T20:55:01Z","level":"INFO","msg":"","method":"GET","status":200,"url":"/users","took":1420500}`
		got := formatLogLine(in)

		if !strings.Contains(got, "GET /users") {
			t.Errorf("expected compact method and URL, got %q", got)
		}
		if !strings.Contains(got, "\033[32m200\033[0m") {
			t.Errorf("expected green 200 status, got %q", got)
		}
		if !strings.Contains(got, "1.42ms") {
			t.Errorf("expected formatted duration, got %q", got)
		}
	})

	t.Run("error log with quoted attribute value", func(t *testing.T) {
		in := `{"time":"2026-12-30T20:55:02Z","level":"ERROR","msg":"panic","error":"something went wrong","method":"POST","url":"/submit"}`
		got := formatLogLine(in)

		if !strings.Contains(got, "\033[31mERROR\033[0m") {
			t.Errorf("expected red ERROR level, got %q", got)
		}
		if !strings.Contains(got, `"something went wrong"`) {
			t.Errorf("expected quoted error string, got %q", got)
		}
	})

	t.Run("plain text passes through unchanged", func(t *testing.T) {
		in := "Hello, world!"
		if got := formatLogLine(in); got != in {
			t.Errorf("expected %q, got %q", in, got)
		}
	})

	t.Run("non-slog JSON passes through unchanged", func(t *testing.T) {
		in := `{"foo":"bar","count":3}`
		if got := formatLogLine(in); got != in {
			t.Errorf("expected %q, got %q", in, got)
		}
	})

	t.Run("invalid JSON passes through unchanged", func(t *testing.T) {
		in := `{not valid json}`
		if got := formatLogLine(in); got != in {
			t.Errorf("expected %q, got %q", in, got)
		}
	})
}

func TestCustomWriterLongLine(t *testing.T) {
	var buf bytes.Buffer
	cw := &customWriter{
		writer: &buf,
		prefix: "app",
		color:  colors[0],
	}

	longVal := strings.Repeat("a", 100_000)
	input := `{"time":"2026-12-30T20:55:00Z","level":"INFO","msg":"big","payload":"` + longVal + `"}` + "\n"

	n, err := cw.Write([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error writing long line: %v", err)
	}
	if n != len(input) {
		t.Fatalf("expected %d bytes written, got %d", len(input), n)
	}
	if !strings.Contains(buf.String(), longVal) {
		t.Fatal("expected long payload in output")
	}
}
