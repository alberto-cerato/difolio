package diff

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alberto-cerato/difolio/internal/model"
)

// A flow belongs to one side. Retain the actual line, not Word.LineIndex
// (the index of the word within that line). Never mutate the source geometry.
type occurrence struct {
	spread int
	block  *model.TextBlock
	line   *model.TextLine
	word   *model.Word
}

func (o occurrence) drawable() bool {
	b := o.word.BBox
	return !b.IsEmpty() && !math.IsNaN(b.X+b.Y+b.Width+b.Height) && !math.IsInf(b.Right(), 0) && !math.IsInf(b.Bottom(), 0)
}

type token struct {
	key   string
	parts []occurrence
}

func (t token) first() occurrence { return t.parts[0] }

type phraseContext struct{ before, word, after string }

// An empty neighbor denotes the boundary of this flow; empty words are
// excluded during collection, so it cannot collide with interior text.
func contextAt(words []occurrence, start, end int, key string) phraseContext {
	ctx := phraseContext{word: key}
	if start > 0 {
		ctx.before = words[start-1].word.Normalized
	}
	if end < len(words) {
		ctx.after = words[end].word.Normalized
	}
	return ctx
}

// A printed hyphen can be lexical. Only remove it with independent evidence
// of the intact spelling in the same context on the split side as well.
func wrapContexts(words []occurrence) map[phraseContext]bool {
	index := make(map[phraseContext]bool)
	for i, w := range words {
		index[contextAt(words, i, i+1, w.word.Normalized)] = true
	}
	return index
}

func tokens(words, other []occurrence) []token {
	out := make([]token, 0, len(words))
	var here, there map[phraseContext]bool
	for i := 0; i < len(words); i++ {
		o := words[i]
		key := o.word.Normalized
		start := i
		if i+1 < len(words) && canJoin(o, words[i+1]) {
			if there == nil {
				there = wrapContexts(other)
			}
			ctx := contextAt(words, i, i+2, key+words[i+1].word.Normalized)
			if there[ctx] {
				key = ctx.word
				i++
			} else {
				stem := strings.TrimSuffix(strings.TrimSuffix(key, "-"), "\u00ad")
				ctx.word = stem + words[i+1].word.Normalized
				if strings.HasSuffix(key, "-") && here == nil {
					here = wrapContexts(words)
				}
				if there[ctx] && (strings.HasSuffix(key, "\u00ad") || here[ctx]) {
					key = ctx.word
					i++
				}
			}
		}
		out = append(out, token{key, words[start : i+1]})
	}
	return out
}

func canJoin(a, b occurrence) bool {
	if a.line == b.line || a.block.ColumnIndex != b.block.ColumnIndex || b.spread > a.spread+1 {
		return false
	}
	s := a.word.Normalized
	last, n := utf8.DecodeLastRuneInString(s)
	if last != '-' && last != '\u00ad' {
		return false
	}
	prev, _ := utf8.DecodeLastRuneInString(s[:len(s)-n])
	next, _ := utf8.DecodeRuneInString(b.word.Normalized)
	return unicode.IsLetter(prev) && unicode.IsLetter(next)
}
