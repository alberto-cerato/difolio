package render

import (
	"context"
	"fmt"
	"sort"

	"github.com/alberto-cerato/difolio/internal/model"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// pageImporter deep-copies pages and their referenced resources from a source pdfcpu XRefTable
// into a destination XRefTable as self-contained Form XObjects.
type pageImporter struct {
	src   *pdfmodel.Context
	dst   *pdfmodel.XRefTable
	remap map[int]*types.IndirectRef
}

func newPageImporter(src *pdfmodel.Context, dst *pdfmodel.XRefTable) *pageImporter {
	return &pageImporter{
		src:   src,
		dst:   dst,
		remap: make(map[int]*types.IndirectRef),
	}
}

// importPageAsForm converts 1-based pageNr from src into an indirect Form XObject in dst
// whose coordinate space maps [0, 0]..[page.Width, page.Height] in bottom-up PDF points.
func (im *pageImporter) importPageAsForm(ctx context.Context, pageNr int, page model.Page) (*types.IndirectRef, error) {
	if im.src == nil {
		return nil, fmt.Errorf("nil source pdf context for page %d", pageNr)
	}
	pageDict, _, inh, err := im.src.PageDict(ctx, pageNr, true)
	if err != nil {
		return nil, fmt.Errorf("read source page %d: %w", pageNr, err)
	}

	content, err := im.src.XRefTable.PageContent(pageDict, pageNr)
	if err != nil {
		// Treat missing/empty content stream as a blank page cleanly.
		content = nil
	}
	// Release source page content stream buffers immediately after reading since
	// each source page is imported at most once.
	releaseSourcePageContents(im.src.XRefTable, pageDict)

	var migratedRes types.Object = types.Dict{}
	if inh != nil && inh.Resources != nil {
		migratedRes, err = im.cloneObject(inh.Resources)
		if err != nil {
			return nil, fmt.Errorf("clone resources for page %d: %w", pageNr, err)
		}
	}

	sd, err := im.dst.NewStreamDictForBuf(content)
	if err != nil {
		return nil, fmt.Errorf("create form stream for page %d: %w", pageNr, err)
	}

	crop := page.CropBox
	if crop.Width <= 0 || crop.Height <= 0 {
		crop = model.Rect{X: 0, Y: 0, Width: page.Width, Height: page.Height}
	}

	sd.InsertName("Type", "XObject")
	sd.InsertName("Subtype", "Form")
	sd.InsertInt("FormType", 1)
	sd.Insert("BBox", types.Array{
		types.Float(crop.X),
		types.Float(crop.Y),
		types.Float(crop.Right()),
		types.Float(crop.Bottom()),
	})
	sd.Insert("Matrix", formNormalizationMatrix(crop, page.Rotation))
	sd.Insert("Resources", migratedRes)

	if err := sd.Encode(); err != nil {
		return nil, fmt.Errorf("encode form stream for page %d: %w", pageNr, err)
	}
	// Drop uncompressed Content once compressed Raw bytes are generated so dst does
	// not retain both uncompressed and compressed copies across 500+ spreads.
	if len(sd.Raw) > 0 {
		sd.Content = nil
	}

	ref, err := im.dst.IndRefForNewObject(*sd)
	if err != nil {
		return nil, fmt.Errorf("register form xobject for page %d: %w", pageNr, err)
	}
	return ref, nil
}

// formNormalizationMatrix produces the Form /Matrix that maps raw CropBox coordinates
// (with page /Rotate applied) onto [0, 0]..[visibleWidth, visibleHeight].
func formNormalizationMatrix(crop model.Rect, rot int) types.Array {
	cx, cy, cw, ch := crop.X, crop.Y, crop.Width, crop.Height
	switch rot {
	case 90:
		return types.Array{
			types.Float(0), types.Float(-1),
			types.Float(1), types.Float(0),
			types.Float(-cy), types.Float(cx + cw),
		}
	case 180:
		return types.Array{
			types.Float(-1), types.Float(0),
			types.Float(0), types.Float(-1),
			types.Float(cx + cw), types.Float(cy + ch),
		}
	case 270:
		return types.Array{
			types.Float(0), types.Float(1),
			types.Float(-1), types.Float(0),
			types.Float(cy + ch), types.Float(-cx),
		}
	default:
		return types.Array{
			types.Float(1), types.Float(0),
			types.Float(0), types.Float(1),
			types.Float(-cx), types.Float(-cy),
		}
	}
}

func (im *pageImporter) cloneObject(obj types.Object) (types.Object, error) {
	if obj == nil {
		return nil, nil
	}
	switch v := obj.(type) {
	case types.IndirectRef:
		return im.cloneIndirectRef(v)
	case *types.IndirectRef:
		if v == nil {
			return nil, nil
		}
		return im.cloneIndirectRef(*v)
	case types.Dict:
		return im.cloneDict(v)
	case types.Array:
		out := make(types.Array, len(v))
		for i, elem := range v {
			c, err := im.cloneObject(elem)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case types.StreamDict:
		return im.cloneStreamDict(&v)
	case *types.StreamDict:
		return im.cloneStreamDict(v)
	default:
		return obj.Clone(), nil
	}
}

func (im *pageImporter) cloneIndirectRef(ref types.IndirectRef) (types.Object, error) {
	srcNr := ref.ObjectNumber.Value()
	if existing, ok := im.remap[srcNr]; ok {
		return *types.NewIndirectRef(existing.ObjectNumber.Value(), existing.GenerationNumber.Value()), nil
	}

	resolved, err := im.src.XRefTable.Dereference(ref)
	if err != nil {
		return nil, fmt.Errorf("dereference object %d: %w", srcNr, err)
	}
	if resolved == nil {
		return nil, nil
	}

	// Reserve destination object number before recursing to break cyclic references safely.
	placeholderRef, err := im.dst.IndRefForNewObject(types.Dict{})
	if err != nil {
		return nil, fmt.Errorf("reserve object for %d: %w", srcNr, err)
	}
	im.remap[srcNr] = placeholderRef

	cloned, err := im.cloneObject(resolved)
	if err != nil {
		return nil, err
	}
	if entry, ok := im.dst.Find(placeholderRef.ObjectNumber.Value()); ok && entry != nil {
		entry.Object = cloned
	}
	// Return types.IndirectRef by value: pdfcpu's serializer only writes value IndirectRefs,
	// silently dropping *types.IndirectRef pointers inside Dicts and Arrays.
	return *types.NewIndirectRef(placeholderRef.ObjectNumber.Value(), placeholderRef.GenerationNumber.Value()), nil
}

func (im *pageImporter) cloneDict(d types.Dict) (types.Dict, error) {
	// Iterate keys in sorted order for deterministic object allocation.
	keys := make([]string, 0, len(d))
	for k := range d {
		// Skip /Parent links inside page/struct trees to avoid pulling unrelated pages.
		if k == "Parent" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make(types.Dict, len(keys))
	for _, k := range keys {
		c, err := im.cloneObject(d[k])
		if err != nil {
			return nil, err
		}
		if c != nil {
			out[k] = c
		}
	}
	return out, nil
}

func (im *pageImporter) cloneStreamDict(sd *types.StreamDict) (types.StreamDict, error) {
	if sd == nil {
		return types.StreamDict{}, nil
	}
	clonedDict, err := im.cloneDict(sd.Dict)
	if err != nil {
		return types.StreamDict{}, err
	}
	clonedDict.Delete("Length")

	var rawCopy, contentCopy []byte
	if len(sd.Raw) > 0 {
		rawCopy = make([]byte, len(sd.Raw))
		copy(rawCopy, sd.Raw)
	} else if len(sd.Content) > 0 {
		contentCopy = make([]byte, len(sd.Content))
		copy(contentCopy, sd.Content)
	}

	filters := make([]types.PDFFilter, len(sd.FilterPipeline))
	copy(filters, sd.FilterPipeline)

	var streamLen *int64
	if len(rawCopy) > 0 {
		l := int64(len(rawCopy))
		streamLen = &l
		clonedDict.InsertInt("Length", len(rawCopy))
	} else if len(contentCopy) > 0 {
		l := int64(len(contentCopy))
		streamLen = &l
		clonedDict.InsertInt("Length", len(contentCopy))
	}

	out := types.StreamDict{
		Dict:           clonedDict,
		Raw:            rawCopy,
		Content:        contentCopy,
		StreamLength:   streamLen,
		FilterPipeline: filters,
	}
	if len(out.Raw) == 0 && len(out.Content) > 0 {
		if err := out.Encode(); err != nil {
			return types.StreamDict{}, fmt.Errorf("encode cloned stream: %w", err)
		}
		if len(out.Raw) > 0 {
			out.Content = nil
		}
	}
	return out, nil
}

func releaseSourcePageContents(xRef *pdfmodel.XRefTable, pageDict types.Dict) {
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
			sd.Raw = nil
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
