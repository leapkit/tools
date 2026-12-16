package flagutil_test

import (
	"flag"
	"io"
	"reflect"
	"strings"
	"testing"

	"go.leapkit.dev/tools/internal/flagutil"
)

func TestParse(t *testing.T) {
	type parsed struct {
		folder  string
		verbose bool
		args    []string
	}

	parse := func(t *testing.T, args []string) (parsed, error) {
		t.Helper()

		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.SetOutput(io.Discard)

		var result parsed
		fs.StringVar(&result.folder, "migration.folder", "internal/migrations", "migration folder")
		fs.BoolVar(&result.verbose, "verbose", false, "enable verbose logging")

		gotArgs, err := flagutil.Parse(fs, args)
		result.args = gotArgs

		return result, err
	}

	tests := []struct {
		name    string
		args    []string
		want    parsed
		wantErr bool
	}{
		{
			name: "flags before positional arguments",
			args: []string{"--migration.folder=custom", "migrate", "up"},
			want: parsed{folder: "custom", args: []string{"migrate", "up"}},
		},
		{
			name: "flags after positional arguments",
			args: []string{"migrate", "up", "--migration.folder=custom"},
			want: parsed{folder: "custom", args: []string{"migrate", "up"}},
		},
		{
			name: "space separated value",
			args: []string{"migrate", "--migration.folder", "custom", "up"},
			want: parsed{folder: "custom", args: []string{"migrate", "up"}},
		},
		{
			name: "single dash value",
			args: []string{"migrate", "-migration.folder", "custom"},
			want: parsed{folder: "custom", args: []string{"migrate"}},
		},
		{
			name: "boolean flag does not consume positional argument",
			args: []string{"migrate", "--verbose", "up"},
			want: parsed{folder: "internal/migrations", verbose: true, args: []string{"migrate", "up"}},
		},
		{
			name: "boolean flag with value",
			args: []string{"migrate", "--verbose=false"},
			want: parsed{folder: "internal/migrations", args: []string{"migrate"}},
		},
		{
			name: "flag value can look like a flag",
			args: []string{"migrate", "--migration.folder", "--weird"},
			want: parsed{folder: "--weird", args: []string{"migrate"}},
		},
		{
			name: "arguments after terminator are positional",
			args: []string{"migrate", "--", "--migration.folder=ignored", "-xyz"},
			want: parsed{folder: "internal/migrations", args: []string{"migrate", "--migration.folder=ignored", "-xyz"}},
		},
		{
			name:    "unknown flag",
			args:    []string{"migrate", "--unknown"},
			wantErr: true,
		},
		{
			name:    "missing flag value",
			args:    []string{"migrate", "--migration.folder"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parse(t, tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("unexpected result:\n got: %+v\nwant: %+v", got, tt.want)
			}
		})
	}

	t.Run("unknown flag error mentions flag", func(t *testing.T) {
		_, err := parse(t, []string{"--unknown"})
		if err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Fatalf("expected unknown flag error, got %v", err)
		}
	})
}
