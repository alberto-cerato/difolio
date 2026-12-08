package extract

import (
	"bytes"
	"encoding/hex"
	"math"
	"strconv"

	"github.com/alberto-cerato/difolio/internal/model"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// matrix represents a 2D PDF affine transform [a b 0; c d 0; e f 1].
type matrix [6]float64

func identityMatrix() matrix {
	return matrix{1, 0, 0, 1, 0, 0}
}

// mul multiplies m1 * m2 following PDF row-vector convention: [x y 1] * m1 * m2.
func (m matrix) mul(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[1]*n[2],
		m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2],
		m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4],
		m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

func (m matrix) apply(x, y float64) (float64, float64) {
	return x*m[0] + y*m[2] + m[4], x*m[1] + y*m[3] + m[5]
}

type gState struct {
	ctm         matrix
	fontName    string
	font        *fontInfo
	fontSize    float64
	charSpace   float64
	wordSpace   float64
	hScale      float64
	leading     float64
	rise        float64
	strokeColor string
	fillColor   string
}

func defaultGState() gState {
	return gState{
		ctm:         identityMatrix(),
		font:        loadFont(nil, nil),
		fontSize:    12,
		hScale:      1.0,
		strokeColor: "0",
		fillColor:   "0",
	}
}

type streamTokenKind int

const (
	tokNumber streamTokenKind = iota
	tokString
	tokName
	tokArray
	tokOp
	tokInlineImage
)

type streamToken struct {
	kind       streamTokenKind
	num        float64
	str        []byte
	op         string
	arr        []streamToken
	inlineDict map[string]streamToken
	inlineData []byte
}

type pathAccumulator struct {
	points   []model.Point
	segments int
	hasCurve bool
	curX     float64
	curY     float64
	startX   float64
	startY   float64
	hasPoint bool
}

func (p *pathAccumulator) reset() {
	p.points = p.points[:0]
	p.segments = 0
	p.hasCurve = false
	p.hasPoint = false
}

func (p *pathAccumulator) addPt(x, y float64) {
	p.points = append(p.points, model.Point{X: x, Y: y})
	p.hasPoint = true
}

type pageInterpreter struct {
	xRef      *pdfmodel.XRefTable
	page      model.Page
	side      string
	spans     []model.TextSpan
	images    []model.VisualAsset
	paths     []paintedPath
	fontCache map[string]*fontInfo
}

func parsePageContent(xRef *pdfmodel.XRefTable, resources types.Dict, content []byte, page model.Page, side string) ([]model.TextSpan, []model.VisualAsset) {
	interp := &pageInterpreter{
		xRef:      xRef,
		page:      page,
		side:      side,
		fontCache: make(map[string]*fontInfo),
	}
	interp.execStream(resources, content, defaultGState(), 0)
	assets := finalizeAssets(interp.images, interp.paths, interp.spans, page, side)
	return interp.spans, assets
}

func (p *pageInterpreter) execStream(resources types.Dict, content []byte, initial gState, depth int) {
	if depth > 8 || len(content) == 0 {
		return
	}
	tokens := tokenizeContentStream(content)
	state := initial
	var stack []gState
	var operands []streamToken

	inText := false
	tm := identityMatrix()
	tlm := identityMatrix()
	var curPath pathAccumulator

	for _, tok := range tokens {
		if tok.kind == tokInlineImage {
			p.recordInlineImage(tok.inlineDict, tok.inlineData, state.ctm)
			operands = operands[:0]
			continue
		}
		if tok.kind != tokOp {
			operands = append(operands, tok)
			continue
		}

		op := tok.op
		switch op {
		case "q":
			stack = append(stack, state)
		case "Q":
			if len(stack) > 0 {
				state = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case "cm":
			if len(operands) >= 6 {
				m := matrix{
					opNum(operands, 0), opNum(operands, 1),
					opNum(operands, 2), opNum(operands, 3),
					opNum(operands, 4), opNum(operands, 5),
				}
				state.ctm = m.mul(state.ctm)
			}
		case "BT":
			inText = true
			tm = identityMatrix()
			tlm = identityMatrix()
		case "ET":
			inText = false
		case "Tf":
			if len(operands) >= 2 {
				fontKey := string(operands[0].str)
				state.fontName = fontKey
				state.fontSize = opNum(operands, 1)
				state.font = p.resolveFont(resources, fontKey)
			}
		case "Tc":
			if len(operands) >= 1 {
				state.charSpace = opNum(operands, 0)
			}
		case "Tw":
			if len(operands) >= 1 {
				state.wordSpace = opNum(operands, 0)
			}
		case "Tz":
			if len(operands) >= 1 {
				state.hScale = opNum(operands, 0) / 100.0
				if state.hScale == 0 {
					state.hScale = 1.0
				}
			}
		case "TL":
			if len(operands) >= 1 {
				state.leading = opNum(operands, 0)
			}
		case "Ts":
			if len(operands) >= 1 {
				state.rise = opNum(operands, 0)
			}
		case "Tm":
			if inText && len(operands) >= 6 {
				tm = matrix{
					opNum(operands, 0), opNum(operands, 1),
					opNum(operands, 2), opNum(operands, 3),
					opNum(operands, 4), opNum(operands, 5),
				}
				tlm = tm
			}
		case "Td":
			if inText && len(operands) >= 2 {
				tx, ty := opNum(operands, 0), opNum(operands, 1)
				tlm = matrix{1, 0, 0, 1, tx, ty}.mul(tlm)
				tm = tlm
			}
		case "TD":
			if inText && len(operands) >= 2 {
				tx, ty := opNum(operands, 0), opNum(operands, 1)
				state.leading = -ty
				tlm = matrix{1, 0, 0, 1, tx, ty}.mul(tlm)
				tm = tlm
			}
		case "T*":
			if inText {
				tlm = matrix{1, 0, 0, 1, 0, -state.leading}.mul(tlm)
				tm = tlm
			}
		case "Tj":
			if inText && len(operands) >= 1 && operands[0].kind == tokString {
				tm = p.showTextBytes(operands[0].str, state, tm)
			}
		case "'":
			if inText && len(operands) >= 1 && operands[0].kind == tokString {
				tlm = matrix{1, 0, 0, 1, 0, -state.leading}.mul(tlm)
				tm = tlm
				tm = p.showTextBytes(operands[0].str, state, tm)
			}
		case "\"":
			if inText && len(operands) >= 3 && operands[2].kind == tokString {
				state.wordSpace = opNum(operands, 0)
				state.charSpace = opNum(operands, 1)
				tlm = matrix{1, 0, 0, 1, 0, -state.leading}.mul(tlm)
				tm = tlm
				tm = p.showTextBytes(operands[2].str, state, tm)
			}
		case "TJ":
			if inText && len(operands) >= 1 && operands[0].kind == tokArray {
				for _, elem := range operands[0].arr {
					switch elem.kind {
					case tokString:
						tm = p.showTextBytes(elem.str, state, tm)
					case tokNumber:
						// Negative adjustment moves right; large negative gap (> 180) signals a word space.
						adj := -elem.num / 1000.0 * math.Abs(state.fontSize) * state.hScale
						if elem.num < -180 {
							// Keep explicit advance; layout separates words by spatial gap.
						}
						tm = matrix{1, 0, 0, 1, adj, 0}.mul(tm)
					}
				}
			}
		case "RG", "G", "K":
			state.strokeColor = formatColorSig(op, operands)
		case "rg", "g", "k":
			state.fillColor = formatColorSig(op, operands)
		case "m":
			if len(operands) >= 2 {
				x, y := opNum(operands, 0), opNum(operands, 1)
				curPath.curX, curPath.curY = x, y
				curPath.startX, curPath.startY = x, y
				curPath.addPt(state.ctm.apply(x, y))
			}
		case "l":
			if len(operands) >= 2 {
				x, y := opNum(operands, 0), opNum(operands, 1)
				curPath.curX, curPath.curY = x, y
				curPath.segments++
				curPath.addPt(state.ctm.apply(x, y))
			}
		case "c":
			if len(operands) >= 6 {
				curPath.addPt(state.ctm.apply(opNum(operands, 0), opNum(operands, 1)))
				curPath.addPt(state.ctm.apply(opNum(operands, 2), opNum(operands, 3)))
				x, y := opNum(operands, 4), opNum(operands, 5)
				curPath.curX, curPath.curY = x, y
				curPath.segments++
				curPath.hasCurve = true
				curPath.addPt(state.ctm.apply(x, y))
			}
		case "v", "y":
			if len(operands) >= 4 {
				curPath.addPt(state.ctm.apply(opNum(operands, 0), opNum(operands, 1)))
				x, y := opNum(operands, 2), opNum(operands, 3)
				curPath.curX, curPath.curY = x, y
				curPath.segments++
				curPath.hasCurve = true
				curPath.addPt(state.ctm.apply(x, y))
			}
		case "re":
			if len(operands) >= 4 {
				rx, ry, rw, rh := opNum(operands, 0), opNum(operands, 1), opNum(operands, 2), opNum(operands, 3)
				curPath.addPt(state.ctm.apply(rx, ry))
				curPath.addPt(state.ctm.apply(rx+rw, ry))
				curPath.addPt(state.ctm.apply(rx+rw, ry+rh))
				curPath.addPt(state.ctm.apply(rx, ry+rh))
				curPath.segments += 4
			}
		case "h":
			if curPath.hasPoint {
				curPath.curX, curPath.curY = curPath.startX, curPath.startY
				curPath.segments++
			}
		case "S", "s", "f", "F", "f*", "B", "B*", "b", "b*":
			if curPath.hasPoint {
				p.recordPaintedPath(curPath, op, state.strokeColor, state.fillColor)
			}
			curPath.reset()
		case "n":
			curPath.reset()
		case "Do":
			if len(operands) >= 1 && operands[0].kind == tokName {
				p.handleXObject(resources, string(operands[0].str), state, depth)
			}
		}

		operands = operands[:0]
	}
}

func (p *pageInterpreter) showTextBytes(raw []byte, state gState, tm matrix) matrix {
	fi := state.font
	if fi == nil {
		fi = loadFont(nil, nil)
	}
	text, widthThousandths := fi.decodeBytes(raw)

	fs := math.Abs(state.fontSize)
	if fs <= 0 {
		fs = 12
	}
	// Compute total text-space horizontal advance.
	numChars := len(raw)
	if fi.isCID && fi.codeLen == 2 {
		numChars = (len(raw) + 1) / 2
	}
	spaces := 0
	for _, r := range text {
		if r == ' ' {
			spaces++
		}
	}
	tx := (widthThousandths/1000.0*fs + float64(numChars)*state.charSpace + float64(spaces)*state.wordSpace) * state.hScale

	trm := tm.mul(state.ctm)
	effSize := math.Hypot(trm[2], trm[3]) * fs
	if effSize <= 0 {
		effSize = fs
	}

	if text != "" {
		// Map the 4 corners of the glyph box (descender -0.20*fs to ascender +0.85*fs).
		x0, y0 := trm.apply(0, state.rise-0.20*fs)
		x1, y1 := trm.apply(tx, state.rise-0.20*fs)
		x2, y2 := trm.apply(tx, state.rise+0.85*fs)
		x3, y3 := trm.apply(0, state.rise+0.85*fs)

		bbox := p.pdfQuadToTopDownRect(x0, y0, x1, y1, x2, y2, x3, y3)
		_, baseY := p.pdfPointToTopDown(trm.apply(0, state.rise))

		if !bbox.IsEmpty() {
			p.spans = append(p.spans, model.TextSpan{
				Text:      text,
				BBox:      bbox,
				FontName:  fi.name,
				FontSize:  effSize,
				BaselineY: baseY,
			})
		}
	}

	return matrix{1, 0, 0, 1, tx, 0}.mul(tm)
}

func (p *pageInterpreter) handleXObject(resources types.Dict, name string, state gState, depth int) {
	if p.xRef == nil || resources == nil {
		return
	}
	xobjObj, ok := resources.Find("XObject")
	if !ok {
		return
	}
	xobjDict, err := p.xRef.DereferenceDict(xobjObj)
	if err != nil || xobjDict == nil {
		return
	}
	entry, ok := xobjDict.Find(name)
	if !ok {
		return
	}
	sd, _, err := p.xRef.DereferenceStreamDict(entry)
	if err != nil || sd == nil {
		return
	}

	subtype := sd.NameEntry("Subtype")
	if subtype == nil {
		return
	}

	switch *subtype {
	case "Image":
		p.recordImageXObject(sd, state.ctm)
	case "Form":
		if err := sd.DecodeWithLimit(maxStreamDecodeBytes); err != nil {
			return
		}
		defer func() {
			sd.Content = nil
		}()
		formState := state
		if matObj, ok := sd.Find("Matrix"); ok {
			if arr, err := p.xRef.DereferenceArray(matObj); err == nil && len(arr) >= 6 {
				var fm matrix
				valid := true
				for i := 0; i < 6; i++ {
					if v, ok := pdfNumber(arr[i]); ok {
						fm[i] = v
					} else {
						valid = false
						break
					}
				}
				if valid {
					formState.ctm = fm.mul(formState.ctm)
				}
			}
		}
		formRes := resources
		if resObj, ok := sd.Find("Resources"); ok {
			if rd, err := p.xRef.DereferenceDict(resObj); err == nil && rd != nil {
				formRes = rd
			}
		}
		p.execStream(formRes, sd.Content, formState, depth+1)
	}
}

func (p *pageInterpreter) resolveFont(resources types.Dict, key string) *fontInfo {
	if p.xRef == nil || resources == nil {
		return loadFont(nil, nil)
	}
	fontsObj, ok := resources.Find("Font")
	if !ok {
		return loadFont(nil, nil)
	}
	fontsDict, err := p.xRef.DereferenceDict(fontsObj)
	if err != nil || fontsDict == nil {
		return loadFont(nil, nil)
	}
	fObj, ok := fontsDict.Find(key)
	if !ok {
		return loadFont(nil, nil)
	}
	// Cache by indirect PDF object number so nested Form XObjects that reuse the
	// same resource name (e.g. /F1) never collide with page-level fonts.
	if ir, ok := fObj.(types.IndirectRef); ok {
		cacheKey := strconv.Itoa(ir.ObjectNumber.Value()) + ":" + strconv.Itoa(ir.GenerationNumber.Value())
		if fi, ok := p.fontCache[cacheKey]; ok {
			return fi
		}
		fi := loadFont(p.xRef, fObj)
		p.fontCache[cacheKey] = fi
		return fi
	}
	return loadFont(p.xRef, fObj)
}

// pdfPointToTopDown maps raw PDF user-space coordinates into canonical top-down page coordinates
// accounting for /CropBox origin and /Rotate (0, 90, 180, 270).
func (p *pageInterpreter) pdfPointToTopDown(px, py float64) (float64, float64) {
	cw := p.page.CropBox.Width
	ch := p.page.CropBox.Height
	if cw <= 0 {
		cw = p.page.Width
	}
	if ch <= 0 {
		ch = p.page.Height
	}
	rx := px - p.page.CropBox.X
	ry := py - p.page.CropBox.Y

	switch p.page.Rotation {
	case 90:
		return ry, rx
	case 180:
		return cw - rx, ry
	case 270:
		return ch - ry, cw - rx
	default:
		return rx, ch - ry
	}
}

func (p *pageInterpreter) pdfQuadToTopDownRect(x0, y0, x1, y1, x2, y2, x3, y3 float64) model.Rect {
	pts := [4][2]float64{{x0, y0}, {x1, y1}, {x2, y2}, {x3, y3}}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, pt := range pts {
		tx, ty := p.pdfPointToTopDown(pt[0], pt[1])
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
	return model.NewRect(minX, minY, maxX, maxY)
}

func opNum(ops []streamToken, idx int) float64 {
	if idx < 0 || idx >= len(ops) {
		return 0
	}
	return ops[idx].num
}

func formatColorSig(op string, ops []streamToken) string {
	var b bytes.Buffer
	b.WriteString(op)
	for _, tok := range ops {
		if tok.kind == tokNumber {
			b.WriteByte(':')
			b.WriteString(strconv.FormatFloat(math.Round(tok.num*100)/100, 'f', 2, 64))
		}
	}
	return b.String()
}

// tokenizeContentStream parses raw PDF content-stream bytes into a slice of streamTokens.
func tokenizeContentStream(data []byte) []streamToken {
	var tokens []streamToken
	n := len(data)
	i := 0
	for i < n {
		i = skipWSAndComments(data, i)
		if i >= n {
			break
		}
		c := data[i]
		switch {
		case c == '(':
			s, next := readLiteralString(data, i)
			tokens = append(tokens, streamToken{kind: tokString, str: s})
			i = next
		case c == '<':
			if i+1 < n && data[i+1] == '<' {
				// Skip dictionary inside content stream (e.g., BDC properties).
				i = skipDict(data, i)
			} else {
				s, next := readHexString(data, i)
				tokens = append(tokens, streamToken{kind: tokString, str: s})
				i = next
			}
		case c == '[':
			arr, next := readArray(data, i)
			tokens = append(tokens, streamToken{kind: tokArray, arr: arr})
			i = next
		case c == '/':
			name, next := readName(data, i)
			tokens = append(tokens, streamToken{kind: tokName, str: []byte(name)})
			i = next
		default:
			word, next := readWord(data, i)
			i = next
			if word == "BI" {
				tok, afterEI := readInlineImage(data, i)
				if tok != nil {
					tokens = append(tokens, *tok)
				}
				i = afterEI
				continue
			}
			if v, err := strconv.ParseFloat(word, 64); err == nil {
				tokens = append(tokens, streamToken{kind: tokNumber, num: v})
			} else if word != "" {
				tokens = append(tokens, streamToken{kind: tokOp, op: word})
			}
		}
	}
	return tokens
}

func skipWSAndComments(data []byte, i int) int {
	n := len(data)
	for i < n {
		c := data[i]
		if c == '%' {
			for i < n && data[i] != '\n' && data[i] != '\r' {
				i++
			}
			continue
		}
		if isPDFWS(c) {
			i++
			continue
		}
		break
	}
	return i
}

func isPDFWS(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == 0
}

func isPDFDelim(c byte) bool {
	return c == '(' || c == ')' || c == '<' || c == '>' || c == '[' || c == ']' || c == '{' || c == '}' || c == '/' || c == '%'
}

func readLiteralString(data []byte, i int) ([]byte, int) {
	n := len(data)
	i++ // skip '('
	depth := 1
	var buf bytes.Buffer
	for i < n && depth > 0 {
		c := data[i]
		if c == '\\' && i+1 < n {
			i++
			esc := data[i]
			switch esc {
			case 'n':
				buf.WriteByte('\n')
			case 'r':
				buf.WriteByte('\r')
			case 't':
				buf.WriteByte('\t')
			case 'b':
				buf.WriteByte('\b')
			case 'f':
				buf.WriteByte('\f')
			case '(', ')', '\\':
				buf.WriteByte(esc)
			case '\r':
				if i+1 < n && data[i+1] == '\n' {
					i++
				}
			case '\n':
				// line continuation
			default:
				if esc >= '0' && esc <= '7' {
					val := int(esc - '0')
					for k := 0; k < 2 && i+1 < n && data[i+1] >= '0' && data[i+1] <= '7'; k++ {
						i++
						val = val*8 + int(data[i]-'0')
					}
					buf.WriteByte(byte(val))
				} else {
					buf.WriteByte(esc)
				}
			}
			i++
			continue
		}
		if c == '(' {
			depth++
			buf.WriteByte(c)
		} else if c == ')' {
			depth--
			if depth > 0 {
				buf.WriteByte(c)
			}
		} else {
			buf.WriteByte(c)
		}
		i++
	}
	return buf.Bytes(), i
}

func readHexString(data []byte, i int) ([]byte, int) {
	n := len(data)
	i++ // skip '<'
	var hexBuf bytes.Buffer
	for i < n && data[i] != '>' {
		if !isPDFWS(data[i]) {
			hexBuf.WriteByte(data[i])
		}
		i++
	}
	if i < n {
		i++ // skip '>'
	}
	if hexBuf.Len()%2 == 1 {
		hexBuf.WriteByte('0')
	}
	b, err := hex.DecodeString(hexBuf.String())
	if err != nil {
		return nil, i
	}
	return b, i
}

func readName(data []byte, i int) (string, int) {
	n := len(data)
	i++ // skip '/'
	start := i
	for i < n && !isPDFWS(data[i]) && !isPDFDelim(data[i]) {
		i++
	}
	return string(data[start:i]), i
}

func readWord(data []byte, i int) (string, int) {
	n := len(data)
	start := i
	for i < n && !isPDFWS(data[i]) && !isPDFDelim(data[i]) {
		i++
	}
	if i == start && i < n {
		i++
	}
	return string(data[start:i]), i
}

func readArray(data []byte, i int) ([]streamToken, int) {
	n := len(data)
	i++ // skip '['
	var arr []streamToken
	for i < n {
		i = skipWSAndComments(data, i)
		if i >= n {
			break
		}
		if data[i] == ']' {
			i++
			break
		}
		switch data[i] {
		case '(':
			s, next := readLiteralString(data, i)
			arr = append(arr, streamToken{kind: tokString, str: s})
			i = next
		case '<':
			if i+1 < n && data[i+1] == '<' {
				i = skipDict(data, i)
			} else {
				s, next := readHexString(data, i)
				arr = append(arr, streamToken{kind: tokString, str: s})
				i = next
			}
		case '[':
			sub, next := readArray(data, i)
			arr = append(arr, streamToken{kind: tokArray, arr: sub})
			i = next
		case '/':
			name, next := readName(data, i)
			arr = append(arr, streamToken{kind: tokName, str: []byte(name)})
			i = next
		default:
			w, next := readWord(data, i)
			i = next
			if v, err := strconv.ParseFloat(w, 64); err == nil {
				arr = append(arr, streamToken{kind: tokNumber, num: v})
			}
		}
	}
	return arr, i
}

func skipDict(data []byte, i int) int {
	n := len(data)
	depth := 0
	for i < n {
		if data[i] == '<' && i+1 < n && data[i+1] == '<' {
			depth++
			i += 2
			continue
		}
		if data[i] == '>' && i+1 < n && data[i+1] == '>' {
			depth--
			i += 2
			if depth <= 0 {
				return i
			}
			continue
		}
		if data[i] == '(' {
			_, i = readLiteralString(data, i)
			continue
		}
		i++
	}
	return i
}

func readInlineImage(data []byte, i int) (*streamToken, int) {
	n := len(data)
	dict := make(map[string]streamToken)
	for i < n {
		i = skipWSAndComments(data, i)
		if i >= n {
			return nil, i
		}
		if data[i] == 'I' && i+1 < n && data[i+1] == 'D' && (i+2 >= n || isPDFWS(data[i+2])) {
			i += 2
			if i < n && isPDFWS(data[i]) {
				i++
			}
			break
		}
		if data[i] == '/' {
			key, next := readName(data, i)
			i = skipWSAndComments(data, next)
			if i >= n {
				break
			}
			var val streamToken
			switch data[i] {
			case '/':
				v, nxt := readName(data, i)
				val = streamToken{kind: tokName, str: []byte(v)}
				i = nxt
			case '[':
				sub, nxt := readArray(data, i)
				val = streamToken{kind: tokArray, arr: sub}
				i = nxt
			default:
				w, nxt := readWord(data, i)
				if num, err := strconv.ParseFloat(w, 64); err == nil {
					val = streamToken{kind: tokNumber, num: num}
				} else {
					val = streamToken{kind: tokName, str: []byte(w)}
				}
				i = nxt
			}
			dict[key] = val
		} else {
			i++
		}
	}

	startData := i
	endData := i
	for i+1 < n {
		if isPDFWS(data[i]) && data[i+1] == 'E' && i+2 < n && data[i+2] == 'I' && (i+3 >= n || isPDFWS(data[i+3]) || isPDFDelim(data[i+3])) {
			endData = i
			i += 3
			break
		}
		i++
	}
	imgBytes := make([]byte, endData-startData)
	copy(imgBytes, data[startData:endData])
	return &streamToken{
		kind:       tokInlineImage,
		inlineDict: dict,
		inlineData: imgBytes,
	}, i
}
