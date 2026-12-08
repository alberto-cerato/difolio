// Package cli parses difolio command-line arguments and orchestrates the diff pipeline.
package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/palette"
	"github.com/spf13/pflag"
)

// ErrInvalidArgs indicates a CLI usage or flag validation error (mapped to exit code 2).
var ErrInvalidArgs = errors.New("invalid arguments")

// Config holds validated command-line options for a difolio invocation.
type Config struct {
	OldPath        string
	NewPath        string
	OutputPath     string
	PaletteName    string
	Palette        palette.Palette
	NoSummary      bool
	ShowConnectors bool
	ShowShifts     bool
	PageRange      *diff.PageSet
	GutterWidth    float64
	ShiftThreshold float64
	ShowHelp       bool
	ShowVersion    bool
}

const usageText = `difolio — Semantic, layout-aware side-by-side PDF diff

Usage:
  difolio <old.pdf> <new.pdf> [options]

Arguments:
  <old.pdf>                  Path to the baseline/original PDF file (left page)
  <new.pdf>                  Path to the updated/target PDF file (right page)

Options:
  -o, --output <path>        Output path for the comparison PDF (default "diff.pdf")
      --palette <name>       Color scheme: default | colorblind (default "default")
      --no-summary           Skip generating the Page 1 Summary Cover Page
      --show-connectors      Draw gutter connector splines linking matching blocks
      --show-shifts          Draw faint dotted outlines around shifted unchanged blocks
      --pages <range>        Page/spread subset filter, 1-based inclusive (e.g. "1-5,8")
  -h, --help                 Show this help message and exit
  -v, --version              Show version information and exit

Exit Codes:
  0  Success (comparison completed, regardless of whether diffs were found)
  1  Runtime or I/O error (missing, unreadable, corrupt, encrypted, or unwritable PDF)
  2  Invalid CLI arguments
`

// WriteUsage writes the CLI help message to w.
func WriteUsage(w io.Writer) {
	_, _ = io.WriteString(w, usageText)
}

// ParseArgs parses and validates CLI arguments according to contracts/cli-contract.md.
func ParseArgs(args []string) (Config, error) {
	cfg := Config{
		OutputPath:     "diff.pdf",
		PaletteName:    "default",
		GutterWidth:    30.0,
		ShiftThreshold: 4.0,
	}

	var pagesRaw string
	fs := pflag.NewFlagSet("difolio", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.SetInterspersed(true)

	fs.StringVarP(&cfg.OutputPath, "output", "o", "diff.pdf", "output path for comparison PDF")
	fs.StringVar(&cfg.PaletteName, "palette", "default", "color palette: default or colorblind")
	fs.BoolVar(&cfg.NoSummary, "no-summary", false, "skip summary cover page")
	fs.BoolVar(&cfg.ShowConnectors, "show-connectors", false, "enable gutter connectors between matching blocks")
	fs.BoolVar(&cfg.ShowShifts, "show-shifts", false, "show dotted boxes for shifted unchanged blocks")
	fs.StringVar(&pagesRaw, "pages", "", "1-based inclusive page/spread range (e.g. 1-5,8)")
	fs.BoolVarP(&cfg.ShowHelp, "help", "h", false, "show help")
	fs.BoolVarP(&cfg.ShowVersion, "version", "v", false, "show version")

	if err := fs.Parse(args); err != nil {
		return Config{}, fmt.Errorf("%w: %v", ErrInvalidArgs, err)
	}

	if cfg.ShowHelp || cfg.ShowVersion {
		return cfg, nil
	}

	pos := fs.Args()
	if len(pos) != 2 {
		return Config{}, fmt.Errorf("%w: expected exactly 2 PDF arguments (<old.pdf> <new.pdf>), got %d", ErrInvalidArgs, len(pos))
	}
	cfg.OldPath = pos[0]
	cfg.NewPath = pos[1]

	if strings.TrimSpace(cfg.OutputPath) == "" {
		return Config{}, fmt.Errorf("%w: --output path must not be empty", ErrInvalidArgs)
	}

	pal, err := palette.Lookup(cfg.PaletteName)
	if err != nil {
		return Config{}, fmt.Errorf("%w: %v", ErrInvalidArgs, err)
	}
	cfg.Palette = pal

	if fs.Changed("pages") {
		ps, err := ParsePageRange(pagesRaw)
		if err != nil {
			return Config{}, fmt.Errorf("%w: invalid --pages value %q: %v", ErrInvalidArgs, pagesRaw, err)
		}
		cfg.PageRange = ps
	}

	return cfg, nil
}

// ParsePageRange parses a 1-based inclusive page/spread range specification (e.g. "1-5,8").
func ParsePageRange(spec string) (*diff.PageSet, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, errors.New("empty page specification")
	}
	parts := strings.Split(spec, ",")
	var pages []int
	for _, raw := range parts {
		item := strings.TrimSpace(raw)
		if item == "" {
			return nil, errors.New("empty segment in page list")
		}
		if strings.Contains(item, "-") {
			bounds := strings.Split(item, "-")
			if len(bounds) != 2 {
				return nil, fmt.Errorf("malformed range %q", item)
			}
			lo, err := parsePositivePage(bounds[0])
			if err != nil {
				return nil, fmt.Errorf("invalid range start in %q: %w", item, err)
			}
			hi, err := parsePositivePage(bounds[1])
			if err != nil {
				return nil, fmt.Errorf("invalid range end in %q: %w", item, err)
			}
			if lo > hi {
				return nil, fmt.Errorf("reversed range %q (%d > %d)", item, lo, hi)
			}
			if hi-lo > 100000 {
				return nil, fmt.Errorf("range %q is excessively large", item)
			}
			for p := lo; p <= hi; p++ {
				pages = append(pages, p)
			}
		} else {
			p, err := parsePositivePage(item)
			if err != nil {
				return nil, err
			}
			pages = append(pages, p)
		}
	}
	return diff.NewPageSet(pages), nil
}

func parsePositivePage(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("missing page number")
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("non-numeric page %q", s)
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("page number %q must be >= 1", s)
	}
	return n, nil
}
