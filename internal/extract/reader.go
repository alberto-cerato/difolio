// Package extract parses input PDF documents and extracts positioned text runs and visual assets.
package extract

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alberto-cerato/difolio/internal/model"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

var (
	// ErrFileNotFound indicates that an input PDF file does not exist or cannot be opened.
	ErrFileNotFound = errors.New("pdf file not found")
	// ErrEncryptedPDF indicates that an input PDF is encrypted and cannot be read without credentials.
	ErrEncryptedPDF = errors.New("encrypted pdf is not supported")
	// ErrCorruptPDF indicates that an input file is not a valid or readable PDF document.
	ErrCorruptPDF = errors.New("corrupt or unreadable pdf")
)

const maxStreamDecodeBytes int64 = 128 * 1024 * 1024

// OpenContext opens and parses a PDF file into a validated pdfcpu Context,
// classifying missing, encrypted, and corrupt files with sentinel errors.
func OpenContext(ctx context.Context, path string) (*pdfmodel.Context, os.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, fmt.Errorf("open pdf %q: %w", path, err)
	}

	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("%w: %s", ErrFileNotFound, path)
		}
		return nil, nil, fmt.Errorf("stat pdf %q: %w", path, err)
	}
	if info.IsDir() {
		return nil, nil, fmt.Errorf("%w: %s is a directory", ErrCorruptPDF, path)
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open pdf %q: %w", path, err)
	}
	defer func() {
		_ = f.Close()
	}()

	conf := pdfmodel.NewStatelessConfiguration()
	conf.ValidationMode = pdfmodel.ValidationRelaxed
	conf.CheckFileNameExt = false

	pdfCtx, err := api.ReadContext(ctx, f, conf)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "password") || strings.Contains(lower, "encrypt") || strings.Contains(lower, "crypt") {
			return nil, nil, fmt.Errorf("%w: %s", ErrEncryptedPDF, path)
		}
		return nil, nil, fmt.Errorf("%w (%s): %v", ErrCorruptPDF, path, err)
	}

	if pdfCtx.XRefTable == nil {
		return nil, nil, fmt.Errorf("%w: %s missing xref table", ErrCorruptPDF, path)
	}
	if pdfCtx.XRefTable.Encrypt != nil {
		return nil, nil, fmt.Errorf("%w: %s", ErrEncryptedPDF, path)
	}

	if err := pdfCtx.XRefTable.EnsurePageCount(); err != nil {
		return nil, nil, fmt.Errorf("%w (%s): count pages: %v", ErrCorruptPDF, path, err)
	}

	return pdfCtx, info, nil
}

// StreamDocument reads a PDF file page by page, invoking onPage for each extracted page
// and immediately releasing decoded page content stream buffers so peak memory stays
// bounded on book-scale (500+ page) documents.
func StreamDocument(ctx context.Context, path, side string, onPage func(model.Page) error) (model.DocumentMeta, error) {
	pdfCtx, info, err := OpenContext(ctx, path)
	if err != nil {
		return model.DocumentMeta{}, err
	}

	meta := model.DocumentMeta{
		FileName:  filepath.Base(path),
		FileSize:  info.Size(),
		PageCount: pdfCtx.PageCount,
	}

	for pageNr := 1; pageNr <= pdfCtx.PageCount; pageNr++ {
		if err := ctx.Err(); err != nil {
			return model.DocumentMeta{}, fmt.Errorf("extract page %d: %w", pageNr, err)
		}

		pageDict, _, inh, err := pdfCtx.PageDict(ctx, pageNr, true)
		if err != nil {
			return model.DocumentMeta{}, fmt.Errorf("%w (%s page %d): %v", ErrCorruptPDF, path, pageNr, err)
		}

		crop := resolveVisibleBox(inh)
		rot := normalizeRotation(inh.Rotate)

		visW := crop.Width()
		visH := crop.Height()
		if visW <= 0 {
			visW = 612
		}
		if visH <= 0 {
			visH = 792
		}
		if rot == 90 || rot == 270 {
			visW, visH = visH, visW
		}

		page := model.Page{
			Number:   pageNr,
			Width:    visW,
			Height:   visH,
			Rotation: rot,
			CropBox: model.Rect{
				X:      crop.LL.X,
				Y:      crop.LL.Y,
				Width:  crop.Width(),
				Height: crop.Height(),
			},
		}

		content, err := pdfCtx.XRefTable.PageContent(pageDict, pageNr)
		if err == nil && len(content) > 0 {
			spans, assets := parsePageContent(pdfCtx.XRefTable, inh.Resources, content, page, side)
			page.Spans = spans
			page.Assets = assets
		}
		releasePageContentStreams(pdfCtx.XRefTable, pageDict)

		if err := onPage(page); err != nil {
			return model.DocumentMeta{}, err
		}
	}

	return meta, nil
}

// ExtractDocument reads a PDF file and extracts page metadata, positioned text spans,
// and visual assets for every page.
func ExtractDocument(ctx context.Context, path, side string) (model.Document, error) {
	doc := model.Document{
		Path:     path,
		FileName: filepath.Base(path),
	}
	meta, err := StreamDocument(ctx, path, side, func(page model.Page) error {
		doc.Pages = append(doc.Pages, page)
		return nil
	})
	if err != nil {
		return model.Document{}, err
	}
	doc.FileName = meta.FileName
	doc.FileSize = meta.FileSize
	return doc, nil
}

// releasePageContentStreams clears decoded content buffers on a page's /Contents
// stream object(s) so GC can reclaim page stream memory immediately after parsing.
func releasePageContentStreams(xRef *pdfmodel.XRefTable, pageDict types.Dict) {
	if xRef == nil || pageDict == nil {
		return
	}
	contentsObj, ok := pageDict.Find("Contents")
	if !ok {
		return
	}
	clearStream := func(obj types.Object) {
		if sd, _, err := xRef.DereferenceStreamDict(obj); err == nil && sd != nil {
			sd.Content = nil
		}
	}
	if arr, err := xRef.DereferenceArray(contentsObj); err == nil && arr != nil {
		for _, elem := range arr {
			clearStream(elem)
		}
		return
	}
	clearStream(contentsObj)
}

func resolveVisibleBox(inh *pdfmodel.InheritedPageAttrs) *types.Rectangle {
	if inh != nil && inh.CropBox != nil && inh.CropBox.Width() > 0 && inh.CropBox.Height() > 0 {
		return inh.CropBox
	}
	if inh != nil && inh.MediaBox != nil && inh.MediaBox.Width() > 0 && inh.MediaBox.Height() > 0 {
		return inh.MediaBox
	}
	return types.NewRectangle(0, 0, 612, 792)
}

func normalizeRotation(rot int) int {
	r := ((rot % 360) + 360) % 360
	switch r {
	case 90, 180, 270:
		return r
	default:
		return 0
	}
}
