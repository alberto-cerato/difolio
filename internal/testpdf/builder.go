// Package testpdf builds deterministic, valid ISO-32000 PDF fixtures in pure Go for tests.
package testpdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
)

// TextItem specifies a positioned text run in canonical top-down page coordinates.
type TextItem struct {
	X        float64
	Y        float64 // top-down baseline position
	FontSize float64
	Text     string
}

// ImageItem specifies an embedded raster image in canonical top-down page coordinates.
type ImageItem struct {
	X          float64
	Y          float64 // top-down top edge
	Width      float64
	Height     float64
	PixelW     int
	PixelH     int
	Color      color.RGBA
	Pattern    bool // draws a diagonal stripe to distinguish visually different images
	UseJPEG    bool
	FlateLevel int // zlib compression level when UseJPEG is false (0 uses DefaultCompression)
}

// PathItem specifies raw PDF vector drawing operators appended to the page stream.
type PathItem struct {
	RawOps string
}

// PageSpec describes a single page in a synthetic PDF fixture.
type PageSpec struct {
	Width   float64
	Height  float64
	Rotate  int
	Texts   []TextItem
	Images  []ImageItem
	Paths   []PathItem
	RawOps  string
	FormOps string // optional Form XObject content stream drawn on the page
}

// DocumentSpec describes a multi-page synthetic PDF fixture.
type DocumentSpec struct {
	Pages     []PageSpec
	Encrypted bool
}

// Build serializes spec into a valid PDF 1.4 byte slice.
func Build(spec DocumentSpec) ([]byte, error) {
	if len(spec.Pages) == 0 {
		spec.Pages = []PageSpec{{Width: 612, Height: 792}}
	}

	var objects [][]byte
	addObj := func(body []byte) int {
		objects = append(objects, body)
		return len(objects)
	}

	// Reserve object 1 (Catalog) and object 2 (Pages) and object 3 (Helvetica font).
	catalogNum := addObj(nil)
	pagesNum := addObj(nil)
	fontNum := addObj([]byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"))

	pageRefs := make([]int, 0, len(spec.Pages))

	for _, p := range spec.Pages {
		w := p.Width
		if w <= 0 {
			w = 612
		}
		h := p.Height
		if h <= 0 {
			h = 792
		}

		var xobjEntries []string
		var stream bytes.Buffer

		// Emit embedded raster images.
		for idx, img := range p.Images {
			imgObjNum, err := addImageObject(addObj, img)
			if err != nil {
				return nil, fmt.Errorf("build image %d: %w", idx, err)
			}
			name := fmt.Sprintf("Im%d", idx+1)
			xobjEntries = append(xobjEntries, fmt.Sprintf("/%s %d 0 R", name, imgObjNum))
			pdfY := h - (img.Y + img.Height)
			fmt.Fprintf(&stream, "q %.3f 0 0 %.3f %.3f %.3f cm /%s Do Q\n", img.Width, img.Height, img.X, pdfY, name)
		}

		// Emit optional Form XObject.
		if p.FormOps != "" {
			formBody := fmt.Sprintf(
				"<< /Type /XObject /Subtype /Form /BBox [0 0 %.3f %.3f] /Resources << /Font << /F1 %d 0 R >> >> /Length %d >>\nstream\n%s\nendstream",
				w, h, fontNum, len(p.FormOps), p.FormOps,
			)
			formNum := addObj([]byte(formBody))
			xobjEntries = append(xobjEntries, fmt.Sprintf("/Fm1 %d 0 R", formNum))
			stream.WriteString("q /Fm1 Do Q\n")
		}

		// Emit vector path items.
		for _, vp := range p.Paths {
			stream.WriteString(vp.RawOps)
			if !strings.HasSuffix(vp.RawOps, "\n") {
				stream.WriteByte('\n')
			}
		}

		// Emit raw custom operators.
		if p.RawOps != "" {
			stream.WriteString(p.RawOps)
			if !strings.HasSuffix(p.RawOps, "\n") {
				stream.WriteByte('\n')
			}
		}

		// Emit text items.
		for _, txt := range p.Texts {
			fs := txt.FontSize
			if fs <= 0 {
				fs = 12
			}
			pdfY := h - txt.Y
			fmt.Fprintf(&stream, "BT /F1 %.3f Tf 1 0 0 1 %.3f %.3f Tm (%s) Tj ET\n",
				fs, txt.X, pdfY, escapePDFString(txt.Text))
		}

		contentBytes := stream.Bytes()
		contentObj := fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(contentBytes), string(contentBytes))
		contentNum := addObj([]byte(contentObj))

		var resBuf strings.Builder
		resBuf.WriteString(fmt.Sprintf("<< /Font << /F1 %d 0 R >>", fontNum))
		if len(xobjEntries) > 0 {
			resBuf.WriteString(" /XObject << ")
			resBuf.WriteString(strings.Join(xobjEntries, " "))
			resBuf.WriteString(" >>")
		}
		resBuf.WriteString(" >>")

		rotateEntry := ""
		if p.Rotate != 0 {
			rotateEntry = fmt.Sprintf(" /Rotate %d", p.Rotate)
		}

		pageDict := fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.3f %.3f]%s /Resources %s /Contents %d 0 R >>",
			pagesNum, w, h, rotateEntry, resBuf.String(), contentNum,
		)
		pageNum := addObj([]byte(pageDict))
		pageRefs = append(pageRefs, pageNum)
	}

	var kids []string
	for _, ref := range pageRefs {
		kids = append(kids, fmt.Sprintf("%d 0 R", ref))
	}
	objects[pagesNum-1] = []byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pageRefs)))
	objects[catalogNum-1] = []byte(fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesNum))

	encryptEntry := ""
	if spec.Encrypted {
		encNum := addObj([]byte("<< /Filter /Standard /V 1 /R 2 /O <0000000000000000000000000000000000000000000000000000000000000000> /U <0000000000000000000000000000000000000000000000000000000000000000> /P -4 >>"))
		encryptEntry = fmt.Sprintf(" /Encrypt %d 0 R /ID [<0123456789abcdef> <0123456789abcdef>]", encNum)
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects)+1)
	for i, body := range objects {
		offsets[i+1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", i+1)
		out.Write(body)
		out.WriteString("\nendobj\n")
	}

	xrefOffset := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(objects)+1)
	out.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R%s >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, catalogNum, encryptEntry, xrefOffset)

	return out.Bytes(), nil
}

// WriteFile writes a synthetic PDF into dir/name and returns the full file path.
func WriteFile(dir, name string, spec DocumentSpec) (string, error) {
	data, err := Build(spec)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", fmt.Errorf("write fixture pdf: %w", err)
	}
	return p, nil
}

func addImageObject(addObj func([]byte) int, item ImageItem) (int, error) {
	pw := item.PixelW
	if pw <= 0 {
		pw = 16
	}
	ph := item.PixelH
	if ph <= 0 {
		ph = 16
	}

	if item.UseJPEG {
		img := image.NewRGBA(image.Rect(0, 0, pw, ph))
		for y := 0; y < ph; y++ {
			for x := 0; x < pw; x++ {
				c := item.Color
				if item.Pattern && (x+y)%4 == 0 {
					c = color.RGBA{R: 255 - c.R, G: 255 - c.G, B: 255 - c.B, A: 255}
				}
				img.SetRGBA(x, y, c)
			}
		}
		var jb bytes.Buffer
		if err := jpeg.Encode(&jb, img, &jpeg.Options{Quality: 90}); err != nil {
			return 0, fmt.Errorf("encode jpeg fixture: %w", err)
		}
		data := jb.Bytes()
		var obj bytes.Buffer
		fmt.Fprintf(&obj, "<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n",
			pw, ph, len(data))
		obj.Write(data)
		obj.WriteString("\nendstream")
		return addObj(obj.Bytes()), nil
	}

	raw := make([]byte, 0, pw*ph*3)
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			c := item.Color
			if item.Pattern && (x+y)%4 == 0 {
				c = color.RGBA{R: 255 - c.R, G: 255 - c.G, B: 255 - c.B, A: 255}
			}
			raw = append(raw, c.R, c.G, c.B)
		}
	}

	level := item.FlateLevel
	if level == 0 {
		level = zlib.DefaultCompression
	}
	var zb bytes.Buffer
	zw, err := zlib.NewWriterLevel(&zb, level)
	if err != nil {
		return 0, fmt.Errorf("create zlib writer: %w", err)
	}
	if _, err := zw.Write(raw); err != nil {
		return 0, fmt.Errorf("compress image fixture: %w", err)
	}
	if err := zw.Close(); err != nil {
		return 0, fmt.Errorf("close zlib writer: %w", err)
	}
	data := zb.Bytes()
	var obj bytes.Buffer
	fmt.Fprintf(&obj, "<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n",
		pw, ph, len(data))
	obj.Write(data)
	obj.WriteString("\nendstream")
	return addObj(obj.Bytes()), nil
}

func escapePDFString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '(', ')':
			b.WriteByte('\\')
			b.WriteByte(s[i])
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
