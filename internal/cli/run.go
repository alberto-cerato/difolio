package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/extract"
	"github.com/alberto-cerato/difolio/internal/layout"
	"github.com/alberto-cerato/difolio/internal/model"
	"github.com/alberto-cerato/difolio/internal/render"
)

const (
	// ExitSuccess indicates the comparison completed cleanly.
	ExitSuccess = 0
	// ExitRuntimeError indicates a runtime or I/O error.
	ExitRuntimeError = 1
	// ExitInvalidArgs indicates invalid CLI arguments or flags.
	ExitInvalidArgs = 2
)

// Run executes difolio with the provided CLI args and streams, returning the process exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return RunWithClock(ctx, args, stdout, stderr, time.Now)
}

// RunWithClock executes difolio using an injectable clock for deterministic testing.
func RunWithClock(ctx context.Context, args []string, stdout, stderr io.Writer, nowFn func() time.Time) int {
	cfg, err := ParseArgs(args)
	if err != nil {
		if errors.Is(err, ErrInvalidArgs) {
			fmt.Fprintf(stderr, "difolio: %v\nRun 'difolio --help' for usage.\n", err)
			return ExitInvalidArgs
		}
		fmt.Fprintf(stderr, "difolio: %v\n", err)
		return ExitRuntimeError
	}

	if cfg.ShowHelp {
		WriteUsage(stdout)
		return ExitSuccess
	}
	if cfg.ShowVersion {
		fmt.Fprintln(stdout, VersionString())
		return ExitSuccess
	}

	if err := execute(ctx, cfg, nowFn); err != nil {
		fmt.Fprintf(stderr, "difolio: %v\n", err)
		return ExitRuntimeError
	}
	return ExitSuccess
}

func execute(ctx context.Context, cfg Config, nowFn func() time.Time) error {
	// Fail fast before expensive extraction if output path resolves to an input file or bad dir.
	if err := render.ValidateOutputPath(cfg.OutputPath, cfg.OldPath, cfg.NewPath); err != nil {
		return err
	}

	// Stream-extract and analyze each input PDF sequentially so raw spans and
	// pdfcpu extraction contexts are released immediately per page and never
	// held simultaneously across both documents on 500+ page books.
	oldDoc, err := loadAnalyzedDocument(ctx, cfg.OldPath, "old")
	if err != nil {
		return fmt.Errorf("read old pdf: %w", err)
	}
	newDoc, err := loadAnalyzedDocument(ctx, cfg.NewPath, "new")
	if err != nil {
		return fmt.Errorf("read new pdf: %w", err)
	}

	result, err := diff.Compare(oldDoc, newDoc, diff.Options{
		ShiftThreshold: cfg.ShiftThreshold,
		PageRange:      cfg.PageRange,
		Now:            nowFn,
	})
	if err != nil {
		return fmt.Errorf("compare pdfs: %w", err)
	}
	// Release analyzed page slices before rendering opens the output PDF context.
	oldDoc = model.Document{}
	newDoc = model.Document{}

	renderOpts := render.Options{
		NoSummary:      cfg.NoSummary,
		ShowConnectors: cfg.ShowConnectors,
		ShowShifts:     cfg.ShowShifts,
		GutterWidth:    cfg.GutterWidth,
		Version:        ResolvedVersion(),
	}
	if err := render.RenderPDF(ctx, result, cfg.OldPath, cfg.NewPath, cfg.Palette, renderOpts, cfg.OutputPath); err != nil {
		return fmt.Errorf("render comparison pdf: %w", err)
	}
	return nil
}

func loadAnalyzedDocument(ctx context.Context, path, side string) (model.Document, error) {
	doc := model.Document{Path: path}
	meta, err := extract.StreamDocument(ctx, path, side, func(page model.Page) error {
		doc.Pages = append(doc.Pages, layout.AnalyzePage(page, side))
		return nil
	})
	if err != nil {
		return model.Document{}, err
	}
	doc.FileName = meta.FileName
	doc.FileSize = meta.FileSize
	return doc, nil
}
