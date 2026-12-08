package extract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"sort"
	"strings"

	"github.com/alberto-cerato/difolio/internal/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type paintedPath struct {
	bbox        model.Rect
	segments    int
	hasCurve    bool
	op          string
	strokeColor string
	fillColor   string
}

func (p *pageInterpreter) recordImageXObject(sd *types.StreamDict, ctm matrix) {
	if sd == nil {
		return
	}
	// Image XObjects occupy the unit square [0,0]..[1,1] in current user space.
	x0, y0 := ctm.apply(0, 0)
	x1, y1 := ctm.apply(1, 0)
	x2, y2 := ctm.apply(1, 1)
	x3, y3 := ctm.apply(0, 1)
	bbox := p.pdfQuadToTopDownRect(x0, y0, x1, y1, x2, y2, x3, y3)
	if bbox.IsEmpty() {
		return
	}

	pw := 0
	if w := sd.IntEntry("Width"); w != nil {
		pw = *w
	}
	ph := 0
	if h := sd.IntEntry("Height"); h != nil {
		ph = *h
	}

	digest := computeImageDigest(sd, pw, ph)
	p.images = append(p.images, model.VisualAsset{
		PageNumber:   p.page.Number,
		Kind:         model.AssetRasterImage,
		BBox:         bbox,
		PixelWidth:   pw,
		PixelHeight:  ph,
		VisualDigest: digest,
	})
}

func (p *pageInterpreter) recordInlineImage(dict map[string]streamToken, raw []byte, ctm matrix) {
	x0, y0 := ctm.apply(0, 0)
	x1, y1 := ctm.apply(1, 0)
	x2, y2 := ctm.apply(1, 1)
	x3, y3 := ctm.apply(0, 1)
	bbox := p.pdfQuadToTopDownRect(x0, y0, x1, y1, x2, y2, x3, y3)
	if bbox.IsEmpty() {
		return
	}
	pw := int(dict["W"].num)
	if pw == 0 {
		pw = int(dict["Width"].num)
	}
	ph := int(dict["H"].num)
	if ph == 0 {
		ph = int(dict["Height"].num)
	}
	h := sha256.New()
	fmt.Fprintf(h, "inline:%dx%d:", pw, ph)
	if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
		writeCanonicalRGBA(h, img)
	} else {
		h.Write(raw)
	}
	p.images = append(p.images, model.VisualAsset{
		PageNumber:   p.page.Number,
		Kind:         model.AssetRasterImage,
		BBox:         bbox,
		PixelWidth:   pw,
		PixelHeight:  ph,
		VisualDigest: hex.EncodeToString(h.Sum(nil)),
	})
}

func (p *pageInterpreter) recordPaintedPath(acc pathAccumulator, op, strokeColor, fillColor string) {
	if len(acc.points) < 2 {
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, pt := range acc.points {
		tx, ty := p.pdfPointToTopDown(pt.X, pt.Y)
		if tx < minX {
			minX = tx
		}
		if tx > maxX {
			maxX = tx
		}
		if ty < minY {
			minY = ty
		}
		if ty > maxY {
			maxY = ty
		}
	}
	bbox := model.NewRect(minX, minY, maxX, maxY)
	p.paths = append(p.paths, paintedPath{
		bbox:        bbox,
		segments:    acc.segments,
		hasCurve:    acc.hasCurve,
		op:          op,
		strokeColor: strokeColor,
		fillColor:   fillColor,
	})
}

func computeImageDigest(sd *types.StreamDict, pw, ph int) string {
	h := sha256.New()
	fmt.Fprintf(h, "img:%dx%d:", pw, ph)

	// Try decoding standard Go image formats (JPEG/DCTDecode) from raw stream first.
	if len(sd.Raw) > 0 {
		if img, _, err := image.Decode(bytes.NewReader(sd.Raw)); err == nil {
			writeCanonicalRGBA(h, img)
			return hex.EncodeToString(h.Sum(nil))
		}
	}

	// Decode Flate/LZW/ASCII85/RunLength filters via pdfcpu to compare decoded pixel samples
	// rather than raw compressed stream bytes (ignoring lossless recompression differences).
	if err := sd.DecodeWithLimit(maxStreamDecodeBytes); err == nil && len(sd.Content) > 0 {
		// Release decoded pixel buffer immediately after hashing so multi-hundred-page
		// image-heavy documents do not retain uncompressed bitmaps in RAM.
		defer func() {
			sd.Content = nil
		}()
		if img, _, err := image.Decode(bytes.NewReader(sd.Content)); err == nil {
			writeCanonicalRGBA(h, img)
			return hex.EncodeToString(h.Sum(nil))
		}
		cs := colorSpaceName(sd)
		bpc := 8
		if b := sd.IntEntry("BitsPerComponent"); b != nil && *b > 0 {
			bpc = *b
		}
		fmt.Fprintf(h, "raw:%s:%d:", cs, bpc)
		h.Write(sd.Content)
		return hex.EncodeToString(h.Sum(nil))
	}

	// Graceful fallback for exotic filters (e.g., JBIG2/JPX).
	h.Write(sd.Raw)
	return hex.EncodeToString(h.Sum(nil))
}

func writeCanonicalRGBA(w interface{ Write([]byte) (int, error) }, img image.Image) {
	b := img.Bounds()
	row := make([]byte, b.Dx()*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		off := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			row[off] = byte(r >> 8)
			row[off+1] = byte(g >> 8)
			row[off+2] = byte(bl >> 8)
			row[off+3] = byte(a >> 8)
			off += 4
		}
		_, _ = w.Write(row)
	}
}

func colorSpaceName(sd *types.StreamDict) string {
	if cs := sd.NameEntry("ColorSpace"); cs != nil {
		return *cs
	}
	return "unknown"
}

// finalizeAssets filters trivial rules/borders, clusters non-trivial vector paths into
// contiguous VisualAssets via Union-Find, folds interior diagram text labels into each
// vector group's VisualDigest, and assigns deterministic IDs.
func finalizeAssets(images []model.VisualAsset, paths []paintedPath, spans []model.TextSpan, page model.Page, side string) []model.VisualAsset {
	const proximityMargin = 8.0

	// Filter out hairline dividers and full-page decorative border frames.
	filtered := make([]paintedPath, 0, len(paths))
	for _, vp := range paths {
		if isTrivialDecoration(vp, page.Width, page.Height) {
			continue
		}
		filtered = append(filtered, vp)
	}

	// Cluster spatially adjacent/overlapping vector paths using Union-Find.
	n := len(filtered)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	unite := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}

	for i := 0; i < n; i++ {
		expI := filtered[i].bbox.Expand(proximityMargin)
		for j := i + 1; j < n; j++ {
			if expI.Intersects(filtered[j].bbox) {
				unite(i, j)
			}
		}
	}

	groups := make(map[int][]paintedPath)
	for i := 0; i < n; i++ {
		r := find(i)
		groups[r] = append(groups[r], filtered[i])
	}

	// Sort group roots deterministically.
	roots := make([]int, 0, len(groups))
	for r := range groups {
		roots = append(roots, r)
	}
	sort.Ints(roots)

	assets := make([]model.VisualAsset, 0, len(images)+len(roots))
	assets = append(assets, images...)

	for _, r := range roots {
		cluster := groups[r]
		var union model.Rect
		for _, vp := range cluster {
			union = union.Union(vp.bbox)
		}
		// Skip tiny isolated stray marks (< 6pt in both dimensions).
		if union.Width < 6 && union.Height < 6 {
			continue
		}
		interior := spansInsideRect(spans, union)
		hasEnclosedImage := containsAnyImage(union, images)
		// A single simple rectangle framing text or an image (e.g., a bordered footer box,
		// shaded code block, or photo border) is not a standalone vector diagram.
		if len(cluster) == 1 && !cluster[0].hasCurve && cluster[0].segments <= 4 && (len(interior) > 0 || hasEnclosedImage) {
			continue
		}
		// Adjacent unstroked axis-aligned fill rectangles enclosing text or images are table
		// cell background shading rather than a vector diagram.
		if isBackgroundRectShading(cluster) && (len(interior) > 0 || hasEnclosedImage) {
			continue
		}
		assets = append(assets, model.VisualAsset{
			PageNumber:   page.Number,
			Kind:         model.AssetVectorGroup,
			BBox:         union,
			VisualDigest: vectorClusterDigest(cluster, union, interior),
		})
	}

	// Deterministic top-to-bottom, left-to-right ordering before assigning IDs.
	sort.Slice(assets, func(i, j int) bool {
		if math.Abs(assets[i].BBox.Y-assets[j].BBox.Y) > 1.0 {
			return assets[i].BBox.Y < assets[j].BBox.Y
		}
		if math.Abs(assets[i].BBox.X-assets[j].BBox.X) > 1.0 {
			return assets[i].BBox.X < assets[j].BBox.X
		}
		return assets[i].VisualDigest < assets[j].VisualDigest
	})

	for idx := range assets {
		assets[idx].ID = fmt.Sprintf("%s:p%d:a%d", side, page.Number, idx)
	}
	return assets
}

func isTrivialDecoration(vp paintedPath, pageW, pageH float64) bool {
	// Single straight axis-aligned hairline rule (horizontal or vertical divider).
	if vp.segments <= 2 && (vp.bbox.Width < 2.0 || vp.bbox.Height < 2.0) {
		return true
	}
	// Outer page-frame border covering > 90% of page width and height.
	if pageW > 0 && pageH > 0 && vp.segments <= 4 &&
		vp.bbox.Width > 0.90*pageW && vp.bbox.Height > 0.90*pageH {
		return true
	}
	return false
}

func isBackgroundRectShading(cluster []paintedPath) bool {
	if len(cluster) == 0 {
		return false
	}
	for _, vp := range cluster {
		if vp.hasCurve || vp.segments > 4 {
			return false
		}
		if vp.op != "f" && vp.op != "F" && vp.op != "f*" {
			return false
		}
	}
	return true
}

func containsAnyImage(box model.Rect, images []model.VisualAsset) bool {
	if box.IsEmpty() || len(images) == 0 {
		return false
	}
	expanded := box.Expand(2.0)
	for _, img := range images {
		if img.BBox.IsEmpty() {
			continue
		}
		c := img.BBox.Center()
		if c.X >= expanded.X && c.X <= expanded.Right() && c.Y >= expanded.Y && c.Y <= expanded.Bottom() {
			return true
		}
	}
	return false
}

func spansInsideRect(spans []model.TextSpan, box model.Rect) []model.TextSpan {
	if box.IsEmpty() || len(spans) == 0 {
		return nil
	}
	expanded := box.Expand(2.0)
	var out []model.TextSpan
	for _, sp := range spans {
		if sp.BBox.IsEmpty() || strings.TrimSpace(sp.Text) == "" {
			continue
		}
		c := sp.BBox.Center()
		if c.X >= expanded.X && c.X <= expanded.Right() && c.Y >= expanded.Y && c.Y <= expanded.Bottom() {
			out = append(out, sp)
		}
	}
	return out
}

func vectorClusterDigest(cluster []paintedPath, union model.Rect, interiorSpans []model.TextSpan) string {
	// Sort paths inside the cluster relative to the cluster origin so shifted identical
	// vector diagrams produce identical digests.
	type relPath struct {
		rx, ry, rw, rh float64
		seg            int
		op, sc, fc     string
	}
	items := make([]relPath, 0, len(cluster))
	for _, vp := range cluster {
		items = append(items, relPath{
			rx:  math.Round((vp.bbox.X - union.X) * 2),
			ry:  math.Round((vp.bbox.Y - union.Y) * 2),
			rw:  math.Round(vp.bbox.Width * 2),
			rh:  math.Round(vp.bbox.Height * 2),
			seg: vp.segments,
			op:  vp.op,
			sc:  vp.strokeColor,
			fc:  vp.fillColor,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ry != items[j].ry {
			return items[i].ry < items[j].ry
		}
		if items[i].rx != items[j].rx {
			return items[i].rx < items[j].rx
		}
		if items[i].rw != items[j].rw {
			return items[i].rw < items[j].rw
		}
		return items[i].rh < items[j].rh
	})

	h := sha256.New()
	fmt.Fprintf(h, "vec:%d:%.0fx%.0f:", len(items), math.Round(union.Width), math.Round(union.Height))
	for _, it := range items {
		fmt.Fprintf(h, "(%.0f,%.0f,%.0f,%.0f,%d,%s,%s,%s)", it.rx, it.ry, it.rw, it.rh, it.seg, it.op, it.sc, it.fc)
	}

	// Include interior diagram text labels relative to the cluster origin so editing a
	// diagram label triggers IMG CHANGED while shifting an unchanged diagram keeps the same digest.
	if len(interiorSpans) > 0 {
		type relLabel struct {
			rx, ry float64
			text   string
		}
		labels := make([]relLabel, 0, len(interiorSpans))
		for _, sp := range interiorSpans {
			labels = append(labels, relLabel{
				rx:   math.Round((sp.BBox.X - union.X) * 2),
				ry:   math.Round((sp.BBox.Y - union.Y) * 2),
				text: strings.TrimSpace(sp.Text),
			})
		}
		sort.Slice(labels, func(i, j int) bool {
			if labels[i].ry != labels[j].ry {
				return labels[i].ry < labels[j].ry
			}
			if labels[i].rx != labels[j].rx {
				return labels[i].rx < labels[j].rx
			}
			return labels[i].text < labels[j].text
		})
		h.Write([]byte("|txt:"))
		for _, lb := range labels {
			fmt.Fprintf(h, "(%.0f,%.0f,%s)", lb.rx, lb.ry, lb.text)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
