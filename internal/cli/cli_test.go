package cli

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alberto-cerato/difolio/internal/testpdf"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantErr      bool
		wantHelp     bool
		wantVersion  bool
		wantOut      string
		wantPal      string
		wantNoSum    bool
		wantShowConn bool
		wantShifts   bool
	}{
		{
			name:     "help flag exits cleanly",
			args:     []string{"--help"},
			wantHelp: true,
		},
		{
			name:        "version flag exits cleanly",
			args:        []string{"--version"},
			wantVersion: true,
		},
		{
			name:        "short version flag exits cleanly",
			args:        []string{"-v"},
			wantVersion: true,
		},
		{
			name:    "defaults with two positional args",
			args:    []string{"old.pdf", "new.pdf"},
			wantOut: "diff.pdf",
			wantPal: "default",
		},
		{
			name:         "flags after positional arguments",
			args:         []string{"old.pdf", "new.pdf", "-o", "out.pdf", "--palette", "colorblind", "--no-summary", "--show-connectors", "--show-shifts", "--pages", "1-3,5"},
			wantOut:      "out.pdf",
			wantPal:      "colorblind",
			wantNoSum:    true,
			wantShowConn: true,
			wantShifts:   true,
		},
		{
			name:    "flags before positional arguments",
			args:    []string{"--output", "custom.pdf", "old.pdf", "new.pdf"},
			wantOut: "custom.pdf",
			wantPal: "default",
		},
		{name: "missing second positional arg", args: []string{"old.pdf"}, wantErr: true},
		{name: "too many positional args", args: []string{"a.pdf", "b.pdf", "c.pdf"}, wantErr: true},
		{name: "unknown flag", args: []string{"old.pdf", "new.pdf", "--bogus"}, wantErr: true},
		{name: "invalid palette", args: []string{"old.pdf", "new.pdf", "--palette", "rainbow"}, wantErr: true},
		{name: "reversed page range", args: []string{"old.pdf", "new.pdf", "--pages", "5-2"}, wantErr: true},
		{name: "zero page index", args: []string{"old.pdf", "new.pdf", "--pages", "0"}, wantErr: true},
		{name: "non-numeric page range", args: []string{"old.pdf", "new.pdf", "--pages", "1-a"}, wantErr: true},
		{name: "empty segment in pages", args: []string{"old.pdf", "new.pdf", "--pages", "1,,2"}, wantErr: true},
		{name: "empty output flag", args: []string{"old.pdf", "new.pdf", "-o", ""}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseArgs(tc.args)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgs) {
					t.Fatalf("ParseArgs(%v) err = %v, want ErrInvalidArgs", tc.args, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseArgs(%v) unexpected error: %v", tc.args, err)
			}
			if cfg.ShowHelp != tc.wantHelp || cfg.ShowVersion != tc.wantVersion {
				t.Fatalf("ShowHelp=%v ShowVersion=%v, want %v %v", cfg.ShowHelp, cfg.ShowVersion, tc.wantHelp, tc.wantVersion)
			}
			if tc.wantHelp || tc.wantVersion {
				return
			}
			if cfg.OutputPath != tc.wantOut || cfg.Palette.Name != tc.wantPal ||
				cfg.NoSummary != tc.wantNoSum || cfg.ShowConnectors != tc.wantShowConn || cfg.ShowShifts != tc.wantShifts {
				t.Fatalf("unexpected cfg: %+v", cfg)
			}
		})
	}
}

func TestParsePageRange_Deduplication(t *testing.T) {
	ps, err := ParsePageRange("1-3, 2, 3-4, 8")
	if err != nil {
		t.Fatalf("ParsePageRange failed: %v", err)
	}
	for _, wantIn := range []int{1, 2, 3, 4, 8} {
		if !ps.Contains(wantIn) {
			t.Fatalf("expected page %d to be selected", wantIn)
		}
	}
	for _, wantOut := range []int{5, 6, 7, 9} {
		if ps.Contains(wantOut) {
			t.Fatalf("expected page %d NOT to be selected", wantOut)
		}
	}
}

func TestRun_ExitCodesAndStreams(t *testing.T) {
	dir := t.TempDir()
	oldPath, err := testpdf.WriteFile(dir, "old.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Hello"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	newPath, err := testpdf.WriteFile(dir, "new.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Hello world"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	fixedClock := func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }

	tests := []struct {
		name         string
		args         []string
		wantCode     int
		wantStdout   string
		wantStderrIn string
	}{
		{
			name:       "help prints to stdout and exits 0",
			args:       []string{"--help"},
			wantCode:   ExitSuccess,
			wantStdout: "Usage:",
		},
		{
			name:       "version prints to stdout and exits 0",
			args:       []string{"--version"},
			wantCode:   ExitSuccess,
			wantStdout: "difolio ",
		},
		{
			name:     "valid diff exits 0",
			args:     []string{oldPath, newPath, "-o", filepath.Join(dir, "ok.pdf")},
			wantCode: ExitSuccess,
		},
		{
			name:         "invalid args exit 2 with stderr message",
			args:         []string{oldPath},
			wantCode:     ExitInvalidArgs,
			wantStderrIn: "expected exactly 2 PDF arguments",
		},
		{
			name:         "missing input file exits 1",
			args:         []string{filepath.Join(dir, "missing.pdf"), newPath, "-o", filepath.Join(dir, "miss.pdf")},
			wantCode:     ExitRuntimeError,
			wantStderrIn: "not found",
		},
		{
			name:         "output overwriting input exits 1",
			args:         []string{oldPath, newPath, "-o", oldPath},
			wantCode:     ExitRuntimeError,
			wantStderrIn: "must not overwrite",
		},
		{
			name:         "empty page range intersection exits 1",
			args:         []string{oldPath, newPath, "-o", filepath.Join(dir, "empty.pdf"), "--pages", "50-60"},
			wantCode:     ExitRuntimeError,
			wantStderrIn: "matches no spreads",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := RunWithClock(context.Background(), tc.args, &stdout, &stderr, fixedClock)
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr=%q)", code, tc.wantCode, stderr.String())
			}
			if tc.wantStdout != "" && !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Fatalf("stdout = %q, want substring %q", stdout.String(), tc.wantStdout)
			}
			if tc.wantStderrIn != "" && !strings.Contains(strings.ToLower(stderr.String()), strings.ToLower(tc.wantStderrIn)) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), tc.wantStderrIn)
			}
		})
	}
}
