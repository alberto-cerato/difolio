package extract

import (
	"bytes"
	"encoding/hex"
	"math"
	"strings"
	"unicode/utf16"

	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// fontInfo captures decoded metrics and character-to-Unicode mappings for a PDF font.
type fontInfo struct {
	name         string
	isCID        bool
	codeLen      int
	toUnicode    map[uint32]string
	encoding     map[byte]string
	widths       map[uint32]float64
	defaultWidth float64
}

func loadFont(xRef *pdfmodel.XRefTable, fontObj types.Object) *fontInfo {
	fi := &fontInfo{
		codeLen:      1,
		toUnicode:    make(map[uint32]string),
		encoding:     winAnsiTable(),
		widths:       make(map[uint32]float64),
		defaultWidth: 556, // Helvetica average fallback (thousandths of em)
	}
	if xRef == nil || fontObj == nil {
		return fi
	}

	dict, err := xRef.DereferenceDict(fontObj)
	if err != nil || dict == nil {
		return fi
	}

	if bf := dict.NameEntry("BaseFont"); bf != nil {
		fi.name = *bf
	}
	if st := dict.NameEntry("Subtype"); st != nil && *st == "Type0" {
		fi.isCID = true
		fi.codeLen = 2
		fi.defaultWidth = 1000
	}

	// Load /Encoding (WinAnsi, MacRoman, PDFDoc, Identity-H, or /Differences dict).
	if encObj, ok := dict.Find("Encoding"); ok {
		loadEncoding(xRef, encObj, fi)
	}

	// Load /ToUnicode CMap stream if present.
	if tuObj, ok := dict.Find("ToUnicode"); ok {
		if sd, _, err := xRef.DereferenceStreamDict(tuObj); err == nil && sd != nil {
			if err := sd.DecodeWithLimit(maxStreamDecodeBytes); err == nil {
				parseToUnicodeCMap(sd.Content, fi)
				sd.Content = nil
			}
		}
	}

	// Load glyph widths for simple fonts (/FirstChar + /Widths) or CID fonts (/DescendantFonts -> /W).
	if fi.isCID {
		loadCIDWidths(xRef, dict, fi)
	} else {
		loadSimpleWidths(xRef, dict, fi)
	}

	return fi
}

func (f *fontInfo) decodeBytes(raw []byte) (string, float64) {
	if len(raw) == 0 {
		return "", 0
	}
	var sb strings.Builder
	var widthSum float64

	if f.isCID && f.codeLen == 2 {
		for i := 0; i < len(raw); i += 2 {
			var code uint32
			if i+1 < len(raw) {
				code = uint32(raw[i])<<8 | uint32(raw[i+1])
			} else {
				code = uint32(raw[i])
			}
			if s, ok := f.toUnicode[code]; ok {
				sb.WriteString(s)
			} else if code >= 0x20 && code <= 0xFFFF {
				sb.WriteRune(rune(code))
			}
			widthSum += f.charWidth(code, ' ')
		}
		return sb.String(), widthSum
	}

	for _, b := range raw {
		code := uint32(b)
		var decoded string
		if s, ok := f.toUnicode[code]; ok {
			decoded = s
		} else if s, ok := f.encoding[b]; ok {
			decoded = s
		} else if b >= 0x20 && b <= 0x7E {
			decoded = string(rune(b))
		}
		sb.WriteString(decoded)
		r := rune(b)
		if decoded != "" {
			for _, dr := range decoded {
				r = dr
				break
			}
		}
		widthSum += f.charWidth(code, r)
	}
	return sb.String(), widthSum
}

func (f *fontInfo) charWidth(code uint32, r rune) float64 {
	if w, ok := f.widths[code]; ok {
		return w
	}
	return standard14Width(r, f.defaultWidth)
}

func loadEncoding(xRef *pdfmodel.XRefTable, encObj types.Object, fi *fontInfo) {
	resolved, err := xRef.Dereference(encObj)
	if err != nil || resolved == nil {
		return
	}
	switch v := resolved.(type) {
	case types.Name:
		applyNamedEncoding(string(v), fi)
	case types.Dict:
		if base := v.NameEntry("BaseEncoding"); base != nil {
			applyNamedEncoding(*base, fi)
		}
		if diffObj, ok := v.Find("Differences"); ok {
			if arr, err := xRef.DereferenceArray(diffObj); err == nil {
				curCode := 0
				for _, item := range arr {
					switch it := item.(type) {
					case types.Integer:
						curCode = int(it)
					case types.Name:
						if curCode >= 0 && curCode <= 255 {
							if s := glyphNameToUnicode(string(it)); s != "" {
								fi.encoding[byte(curCode)] = s
							}
						}
						curCode++
					}
				}
			}
		}
	}
}

func applyNamedEncoding(name string, fi *fontInfo) {
	switch name {
	case "Identity-H", "Identity-V":
		fi.isCID = true
		fi.codeLen = 2
	case "MacRomanEncoding":
		fi.encoding = macRomanTable()
	default:
		fi.encoding = winAnsiTable()
	}
}

func loadSimpleWidths(xRef *pdfmodel.XRefTable, dict types.Dict, fi *fontInfo) {
	firstChar := 0
	if fc := dict.IntEntry("FirstChar"); fc != nil {
		firstChar = *fc
	}
	wObj, ok := dict.Find("Widths")
	if !ok {
		return
	}
	arr, err := xRef.DereferenceArray(wObj)
	if err != nil {
		return
	}
	// ISO 32000-1 §9.6.5: Type 3 font widths are expressed in glyph space scaled by
	// /FontMatrix rather than the implicit 1/1000 scale of Type 1/TrueType fonts.
	// Normalize Type 3 widths to thousandths of text space so downstream layout math
	// stays uniform across all font subtypes.
	scale := 1.0
	if st := dict.NameEntry("Subtype"); st != nil && *st == "Type3" {
		if fmObj, ok := dict.Find("FontMatrix"); ok {
			if fmArr, err := xRef.DereferenceArray(fmObj); err == nil && len(fmArr) >= 1 {
				if a, ok := pdfNumber(fmArr[0]); ok && math.Abs(a) > 0 {
					scale = math.Abs(a) * 1000.0
				}
			}
		}
	}
	for i, item := range arr {
		if w, ok := pdfNumber(item); ok {
			fi.widths[uint32(firstChar+i)] = w * scale
		}
	}
}

func loadCIDWidths(xRef *pdfmodel.XRefTable, dict types.Dict, fi *fontInfo) {
	dfObj, ok := dict.Find("DescendantFonts")
	if !ok {
		return
	}
	dfArr, err := xRef.DereferenceArray(dfObj)
	if err != nil || len(dfArr) == 0 {
		return
	}
	cidDict, err := xRef.DereferenceDict(dfArr[0])
	if err != nil || cidDict == nil {
		return
	}
	if dw, ok := cidDict.Find("DW"); ok {
		if v, ok := pdfNumber(dw); ok && v > 0 {
			fi.defaultWidth = v
		}
	}
	wObj, ok := cidDict.Find("W")
	if !ok {
		return
	}
	wArr, err := xRef.DereferenceArray(wObj)
	if err != nil {
		return
	}
	for i := 0; i < len(wArr); {
		startF, ok := pdfNumber(wArr[i])
		if !ok {
			i++
			continue
		}
		start := uint32(startF)
		if i+1 >= len(wArr) {
			break
		}
		next, err := xRef.Dereference(wArr[i+1])
		if err != nil {
			i += 2
			continue
		}
		if subArr, ok := next.(types.Array); ok {
			for j, item := range subArr {
				if w, ok := pdfNumber(item); ok {
					fi.widths[start+uint32(j)] = w
				}
			}
			i += 2
		} else if endF, ok := pdfNumber(next); ok && i+2 < len(wArr) {
			if w, ok := pdfNumber(wArr[i+2]); ok {
				end := uint32(endF)
				if end >= start && end-start < 65536 {
					for c := start; c <= end; c++ {
						fi.widths[c] = w
					}
				}
			}
			i += 3
		} else {
			i += 2
		}
	}
}

// parseToUnicodeCMap parses beginbfchar/endbfchar and beginbfrange/endbfrange blocks.
func parseToUnicodeCMap(data []byte, fi *fontInfo) {
	tokens := tokenizeCMap(data)
	for i := 0; i < len(tokens); i++ {
		switch tokens[i] {
		case "beginbfchar":
			i++
			for i+1 < len(tokens) && tokens[i] != "endbfchar" {
				src, ok1 := parseHexToken(tokens[i])
				dst, ok2 := parseHexToken(tokens[i+1])
				if ok1 && ok2 {
					if len(src) == 2 {
						fi.isCID = true
						fi.codeLen = 2
					}
					fi.toUnicode[bytesToUint32(src)] = decodeUTF16BE(dst)
				}
				i += 2
			}
		case "beginbfrange":
			i++
			for i+2 < len(tokens) && tokens[i] != "endbfrange" {
				lo, ok1 := parseHexToken(tokens[i])
				hi, ok2 := parseHexToken(tokens[i+1])
				if !ok1 || !ok2 {
					i++
					continue
				}
				if len(lo) == 2 {
					fi.isCID = true
					fi.codeLen = 2
				}
				loCode := bytesToUint32(lo)
				hiCode := bytesToUint32(hi)
				if tokens[i+2] == "[" {
					i += 3
					code := loCode
					for i < len(tokens) && tokens[i] != "]" {
						if dst, ok := parseHexToken(tokens[i]); ok && code <= hiCode {
							fi.toUnicode[code] = decodeUTF16BE(dst)
						}
						code++
						i++
					}
					i++ // skip "]"
				} else {
					dst, ok3 := parseHexToken(tokens[i+2])
					if ok3 && hiCode >= loCode && hiCode-loCode < 65536 && len(dst) > 0 {
						baseVal := bytesToUint32(dst)
						for c := loCode; c <= hiCode; c++ {
							val := baseVal + (c - loCode)
							fi.toUnicode[c] = uint32ToUTF16BE(val, len(dst))
						}
					}
					i += 3
				}
			}
		}
	}
}

func tokenizeCMap(data []byte) []string {
	var out []string
	n := len(data)
	for i := 0; i < n; {
		b := data[i]
		if b == '%' {
			for i < n && data[i] != '\n' && data[i] != '\r' {
				i++
			}
			continue
		}
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\f' || b == 0 {
			i++
			continue
		}
		// PostScript dictionary delimiters << and >>.
		if b == '<' && i+1 < n && data[i+1] == '<' {
			out = append(out, "<<")
			i += 2
			continue
		}
		if b == '>' {
			if i+1 < n && data[i+1] == '>' {
				out = append(out, ">>")
				i += 2
			} else {
				out = append(out, ">")
				i++
			}
			continue
		}
		if b == '<' {
			start := i
			i++
			for i < n && data[i] != '>' {
				i++
			}
			if i < n {
				i++
			}
			out = append(out, string(data[start:i]))
			continue
		}
		if b == '(' {
			start := i
			i++
			depth := 1
			for i < n && depth > 0 {
				switch data[i] {
				case '\\':
					i += 2
					continue
				case '(':
					depth++
				case ')':
					depth--
				}
				i++
			}
			if i > n {
				i = n
			}
			out = append(out, string(data[start:i]))
			continue
		}
		if b == '[' || b == ']' {
			out = append(out, string(b))
			i++
			continue
		}
		start := i
		for i < n {
			c := data[i]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == 0 ||
				c == '<' || c == '>' || c == '[' || c == ']' || c == '(' || c == ')' || c == '%' {
				break
			}
			i++
		}
		if i == start {
			// Guard against any unexpected delimiter so i strictly advances.
			i++
		}
		out = append(out, string(data[start:i]))
	}
	return out
}

func parseHexToken(tok string) ([]byte, bool) {
	if len(tok) < 2 || tok[0] != '<' || tok[len(tok)-1] != '>' {
		return nil, false
	}
	inner := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, tok[1:len(tok)-1])
	if len(inner)%2 == 1 {
		inner += "0"
	}
	b, err := hex.DecodeString(inner)
	if err != nil {
		return nil, false
	}
	return b, true
}

func bytesToUint32(b []byte) uint32 {
	var v uint32
	for _, x := range b {
		v = (v << 8) | uint32(x)
	}
	return v
}

func decodeUTF16BE(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if len(b) == 1 {
		return string(rune(b[0]))
	}
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u16 = append(u16, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return string(utf16.Decode(u16))
}

func uint32ToUTF16BE(val uint32, byteLen int) string {
	if byteLen <= 2 {
		return string(rune(val))
	}
	buf := make([]byte, byteLen)
	for i := byteLen - 1; i >= 0; i-- {
		buf[i] = byte(val & 0xFF)
		val >>= 8
	}
	return decodeUTF16BE(bytes.TrimLeft(buf, "\x00"))
}

func pdfNumber(obj types.Object) (float64, bool) {
	switch v := obj.(type) {
	case types.Float:
		return float64(v), true
	case types.Integer:
		return float64(v), true
	default:
		return 0, false
	}
}

func standard14Width(r rune, fallback float64) float64 {
	switch r {
	case ' ':
		return 278
	case 'i', 'l', 'I', '!', '.', ',', ':', ';', '|', '\'':
		return 278
	case 'f', 'j', 'r', 't', '(', ')', '[', ']', '-':
		return 333
	case 'm', 'w', 'M', 'W':
		return 833
	default:
		if r >= 'A' && r <= 'Z' {
			return 667
		}
		if r >= 'a' && r <= 'z' {
			return 556
		}
		if r >= '0' && r <= '9' {
			return 556
		}
		return fallback
	}
}

func winAnsiTable() map[byte]string {
	m := make(map[byte]string, 224)
	for b := byte(0x20); b <= 0x7E; b++ {
		m[b] = string(rune(b))
	}
	for b := 0xA0; b <= 0xFF; b++ {
		m[byte(b)] = string(rune(b))
	}
	// Windows-1252 extensions in 0x80..0x9F.
	extras := map[byte]rune{
		0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡',
		0x88: 'ˆ', 0x89: '‰', 0x8A: 'Š', 0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž',
		0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—',
		0x98: '˜', 0x99: '™', 0x9A: 'š', 0x9B: '›', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ',
	}
	for k, v := range extras {
		m[k] = string(v)
	}
	return m
}

func macRomanTable() map[byte]string {
	m := make(map[byte]string, 128)
	for b := byte(0x20); b <= 0x7E; b++ {
		m[b] = string(rune(b))
	}
	extras := map[byte]rune{
		0x80: 'Ä', 0x81: 'Å', 0x82: 'Ç', 0x83: 'É', 0x84: 'Ñ', 0x85: 'Ö', 0x86: 'Ü',
		0x87: 'á', 0x88: 'à', 0x89: 'â', 0x8A: 'ä', 0x8B: 'ã', 0x8C: 'å', 0x8D: 'ç',
		0x8E: 'é', 0x8F: 'è', 0x90: 'ê', 0x91: 'ë', 0x92: 'í', 0x93: 'ì', 0x94: 'î',
		0x95: 'ï', 0x96: 'ñ', 0x97: 'ó', 0x98: 'ò', 0x99: 'ô', 0x9A: 'ö', 0x9B: 'õ',
		0x9C: 'ú', 0x9D: 'ù', 0x9E: 'û', 0x9F: 'ü', 0xA5: '•', 0xD0: '–', 0xD1: '—',
		0xD2: '“', 0xD3: '”', 0xD4: '‘', 0xD5: '’',
	}
	for k, v := range extras {
		m[k] = string(v)
	}
	return m
}

func glyphNameToUnicode(name string) string {
	common := map[string]string{
		"space": " ", "exclam": "!", "quotedbl": "\"", "numbersign": "#",
		"dollar": "$", "percent": "%", "ampersand": "&", "quotesingle": "'",
		"parenleft": "(", "parenright": ")", "asterisk": "*", "plus": "+",
		"comma": ",", "hyphen": "-", "minus": "-", "period": ".", "slash": "/",
		"colon": ":", "semicolon": ";", "less": "<", "equal": "=", "greater": ">",
		"question": "?", "at": "@", "bracketleft": "[", "backslash": "\\",
		"bracketright": "]", "underscore": "_", "braceleft": "{", "bar": "|",
		"braceright": "}", "asciitilde": "~", "bullet": "•", "endash": "–",
		"emdash": "—", "quoteleft": "‘", "quoteright": "’", "quotedblleft": "“",
		"quotedblright": "”", "ellipsis": "…", "fi": "fi", "fl": "fl",
		"ff": "ff", "ffi": "ffi", "ffl": "ffl", "copyright": "©", "registered": "®",
		"trademark": "™", "Euro": "€", "degree": "°", "plusminus": "±",
	}
	if s, ok := common[name]; ok {
		return s
	}
	if len(name) == 1 {
		return name
	}
	if strings.HasPrefix(name, "uni") && len(name) == 7 {
		if b, err := hex.DecodeString(name[3:]); err == nil && len(b) == 2 {
			return decodeUTF16BE(b)
		}
	}
	return ""
}
