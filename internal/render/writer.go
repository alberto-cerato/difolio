// Package render composes side-by-side comparison PDFs with vector Form XObjects and diff overlays.
package render

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/extract"
	"github.com/alberto-cerato/difolio/internal/palette"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ErrOutputMatchesInput is returned when the output path resolves to either input PDF file.
var ErrOutputMatchesInput = errors.New("output path must not overwrite an input pdf")

// Options controls visual rendering options for the comparison PDF.
type Options struct {
	NoSummary      bool
	ShowConnectors bool
	ShowShifts     bool
	GutterWidth    float64
}

// RenderPDF builds the complete side-by-side comparison PDF (with optional Summary Cover Page)
// and writes it atomically to outPath.
func RenderPDF(
	ctx context.Context,
	result diff.DiffResult,
	oldPath string,
	newPath string,
	pal palette.Palette,
	opts Options,
	outPath string,
) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}
	if err := ValidateOutputPath(outPath, oldPath, newPath); err != nil {
		return err
	}
	if opts.GutterWidth < 24 || opts.GutterWidth > 36 {
		opts.GutterWidth = 30
	}

	oldCtx, _, err := extract.OpenContext(ctx, oldPath)
	if err != nil {
		return fmt.Errorf("open old pdf for rendering: %w", err)
	}
	newCtx, _, err := extract.OpenContext(ctx, newPath)
	if err != nil {
		return fmt.Errorf("open new pdf for rendering: %w", err)
	}

	conf := pdfmodel.NewStatelessConfiguration()
	conf.ValidationMode = pdfmodel.ValidationRelaxed
	outCtx, err := pdfcpu.CreateContextWithXRefTable(conf, &types.Dim{Width: 792, Height: 612})
	if err != nil {
		return fmt.Errorf("create output pdf context: %w", err)
	}

	dst := outCtx.XRefTable
	pagesRef, err := dst.Pages()
	if err != nil {
		return fmt.Errorf("resolve output pages root: %w", err)
	}
	pagesDict, err := dst.DereferenceDict(*pagesRef)
	if err != nil {
		return fmt.Errorf("dereference output pages dict: %w", err)
	}

	// Register Standard-14 Helvetica and Helvetica-Bold fonts (universally supported, zero embedding bloat).
	fontRegRef, err := dst.IndRefForNewObject(types.Dict{
		"Type":     types.Name("Font"),
		"Subtype":  types.Name("Type1"),
		"BaseFont": types.Name("Helvetica"),
		"Encoding": types.Name("WinAnsiEncoding"),
	})
	if err != nil {
		return fmt.Errorf("register regular font: %w", err)
	}
	fontBoldRef, err := dst.IndRefForNewObject(types.Dict{
		"Type":     types.Name("Font"),
		"Subtype":  types.Name("Type1"),
		"BaseFont": types.Name("Helvetica-Bold"),
		"Encoding": types.Name("WinAnsiEncoding"),
	})
	if err != nil {
		return fmt.Errorf("register bold font: %w", err)
	}

	extGStates, err := createExtGStates(dst, pal)
	if err != nil {
		return err
	}

	oldImporter := newPageImporter(oldCtx, dst)
	newImporter := newPageImporter(newCtx, dst)

	spreadRefs := make([]*types.IndirectRef, 0, len(result.Spreads))
	coverW, coverH := 792.0, 612.0

	for i, sp := range result.Spreads {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("render spread %d: %w", sp.SpreadIndex, err)
		}
		ref, geom, err := buildSpreadPage(
			ctx, dst, pagesRef, fontRegRef, fontBoldRef, extGStates,
			oldImporter, newImporter, sp, pal, opts,
		)
		if err != nil {
			return err
		}
		if i == 0 {
			coverW, coverH = geom.canvasW, geom.canvasH
		}
		spreadRefs = append(spreadRefs, ref)
	}

	kids := make(types.Array, 0, len(spreadRefs)+1)
	if !opts.NoSummary {
		summaryRefs, err := buildSummaryCoverPages(
			dst, pagesRef, fontRegRef, fontBoldRef, extGStates,
			result, spreadRefs, coverW, coverH, pal, opts.ShowConnectors,
		)
		if err != nil {
			return fmt.Errorf("build summary cover pages: %w", err)
		}
		for _, ref := range summaryRefs {
			kids = append(kids, *ref)
		}
	}
	for _, ref := range spreadRefs {
		kids = append(kids, *ref)
	}

	pagesDict["Kids"] = kids
	pagesDict["Count"] = types.Integer(len(kids))
	outCtx.PageCount = len(kids)

	return WriteContextAtomic(ctx, outCtx, outPath, oldPath, newPath)
}

// ValidateOutputPath verifies that outPath does not resolve to oldPath or newPath
// and that its parent directory exists.
func ValidateOutputPath(outPath, oldPath, newPath string) error {
	if outPath == "" {
		return errors.New("output path is empty")
	}

	if sameTargetFile(outPath, oldPath) {
		return fmt.Errorf("%w: %s matches old input %s", ErrOutputMatchesInput, outPath, oldPath)
	}
	if sameTargetFile(outPath, newPath) {
		return fmt.Errorf("%w: %s matches new input %s", ErrOutputMatchesInput, outPath, newPath)
	}

	dir := filepath.Dir(outPath)
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("check output directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("output parent %q is not a directory", dir)
	}
	return nil
}

// sameTargetFile returns true if paths a and b refer to the same filesystem entry.
func sameTargetFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil && errB == nil && absA == absB {
		return true
	}
	infoA, errInfoA := os.Stat(a)
	infoB, errInfoB := os.Stat(b)
	if errInfoA == nil && errInfoB == nil && os.SameFile(infoA, infoB) {
		return true
	}
	realA, errRA := filepath.EvalSymlinks(a)
	realB, errRB := filepath.EvalSymlinks(b)
	if errRA == nil && errRB == nil && realA == realB {
		return true
	}
	return false
}

// WriteAtomic writes content generated by writeFn to a temporary file in the same
// directory as outPath, syncs and closes it explicitly, and atomically renames it into place.
// On any error, the temporary file is removed and any pre-existing outPath remains untouched.
func WriteAtomic(outPath string, writeFn func(w io.Writer) error) (retErr error) {
	dir := filepath.Dir(outPath)
	tmp, err := os.CreateTemp(dir, ".difolio-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp output in %q: %w", dir, err)
	}
	tmpPath := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := writeFn(tmp); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp output %q: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp output %q: %w", tmpPath, err)
	}

	if err := replaceFile(tmpPath, outPath); err != nil {
		return fmt.Errorf("commit output %q: %w", outPath, err)
	}
	renamed = true
	return nil
}

// WriteContextAtomic validates paths and atomically writes pdfCtx to outPath.
func WriteContextAtomic(ctx context.Context, pdfCtx *pdfmodel.Context, outPath, oldPath, newPath string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("write output pdf: %w", err)
	}
	if err := ValidateOutputPath(outPath, oldPath, newPath); err != nil {
		return err
	}
	return WriteAtomic(outPath, func(w io.Writer) error {
		if err := api.WriteContext(ctx, pdfCtx, w); err != nil {
			return fmt.Errorf("serialize output pdf: %w", err)
		}
		return nil
	})
}

func replaceFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if _, statErr := os.Stat(dst); statErr != nil {
		return err
	}
	if err := os.Remove(dst); err != nil {
		return err
	}
	return os.Rename(src, dst)
}
