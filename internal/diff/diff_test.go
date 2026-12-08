package diff

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/alberto-cerato/difolio/internal/model"
)

func makeBlock(side string, pageNum, idx int, y float64, lines ...string) model.TextBlock {
	var tLines []model.TextLine
	var union model.Rect
	curY := y
	for li, text := range lines {
		parts := strings.Fields(text)
		var words []model.Word
		x := 72.0
		var lineBox model.Rect
		for wi, w := range parts {
			ww := float64(len(w)) * 6.5
			wb := model.Rect{X: x, Y: curY, Width: ww, Height: 12}
			words = append(words, model.Word{
				Text:       w,
				Normalized: w,
				BBox:       wb,
				LineIndex:  wi,
			})
			lineBox = lineBox.Union(wb)
			x += ww + 4.0
		}
		tLines = append(tLines, model.TextLine{
			Words:    words,
			Text:     text,
			BBox:     lineBox,
			FontSize: 12,
		})
		union = union.Union(lineBox)
		curY += 15.0
		_ = li
	}
	joined := strings.Join(lines, " ")
	sum := sha256.Sum256([]byte(joined))
	return model.TextBlock{
		ID:             fmt.Sprintf("%s:p%d:b%d", side, pageNum, idx),
		PageNumber:     pageNum,
		Lines:          tLines,
		Text:           joined,
		NormalizedHash: hex.EncodeToString(sum[:]),
		BBox:           union,
	}
}

func makePage(num int, blocks []model.TextBlock, assets ...model.VisualAsset) model.Page {
	return model.Page{
		Number: num,
		Width:  612,
		Height: 792,
		Blocks: blocks,
		Assets: assets,
	}
}

func fixedTime() time.Time {
	return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
}

func TestCompare_IntraPageAndCrossPageReflowSuppression(t *testing.T) {
	// SC-003 + FR-006: Inserting a paragraph near the top of Page 1 shifts P2 down on Page 1
	// and pushes P3 onto Page 2. Neither P2 nor P3 should be flagged as content changes.
	oldDoc := model.Document{
		Path:     "old.pdf",
		FileName: "old.pdf",
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("old", 1, 0, 80, "First paragraph stays at the top of page one."),
				makeBlock("old", 1, 1, 140, "Second unchanged paragraph shifts down on page one."),
				makeBlock("old", 1, 2, 700, "Third unchanged paragraph flows onto page two."),
			}),
			makePage(2, []model.TextBlock{
				makeBlock("old", 2, 0, 80, "Fourth unchanged paragraph stays on page two."),
			}),
		},
	}
	newDoc := model.Document{
		Path:     "new.pdf",
		FileName: "new.pdf",
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("new", 1, 0, 80, "First paragraph stays at the top of page one."),
				makeBlock("new", 1, 1, 120, "Brand new inserted paragraph added right here."),
				makeBlock("new", 1, 2, 200, "Second unchanged paragraph shifts down on page one."),
			}),
			makePage(2, []model.TextBlock{
				makeBlock("new", 2, 0, 80, "Third unchanged paragraph flows onto page two."),
				makeBlock("new", 2, 1, 160, "Fourth unchanged paragraph stays on page two."),
			}),
		},
	}

	res, err := Compare(oldDoc, newDoc, Options{Now: fixedTime})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}

	if res.Scorecard.Additions != 1 || res.Scorecard.Deletions != 0 || res.Scorecard.Modifications != 0 {
		t.Fatalf("Scorecard = %+v, want Additions=1 Deletions=0 Modifications=0", res.Scorecard)
	}
	if len(res.Spreads[0].Shifts) != 1 {
		t.Fatalf("expected 1 intra-page shift on spread 1, got %d", len(res.Spreads[0].Shifts))
	}
	if len(res.Spreads[1].Shifts) < 1 || !res.Spreads[1].Shifts[0].CrossPage {
		t.Fatalf("expected cross-page shift recorded on spread 2, got %+v", res.Spreads[1].Shifts)
	}
}

func TestCompare_TwoTierMacroMicroModification(t *testing.T) {
	// SC-004: Modifying 2 words inside a 15-word line highlights the whole line at macro level
	// and only the 2 removed / 2 replacement words at micro level.
	oldLine := "The quick brown fox jumps over the lazy dog inside a quiet green valley today"
	newLine := "The quick red fox leaps over the lazy dog inside a quiet green valley today"

	oldDoc := model.Document{
		Pages: []model.Page{makePage(1, []model.TextBlock{makeBlock("old", 1, 0, 100, oldLine)})},
	}
	newDoc := model.Document{
		Pages: []model.Page{makePage(1, []model.TextBlock{makeBlock("new", 1, 0, 100, newLine)})},
	}

	res, err := Compare(oldDoc, newDoc, Options{Now: fixedTime})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}
	if res.Scorecard.Modifications != 1 || res.Scorecard.Additions != 0 || res.Scorecard.Deletions != 0 {
		t.Fatalf("Scorecard = %+v, want Modifications=1", res.Scorecard)
	}
	mod := res.Spreads[0].Modifications[0]
	if len(mod.LeftMacroBoxes) != 1 || len(mod.RightMacroBoxes) != 1 {
		t.Fatalf("expected 1 macro line box per side, got left=%d right=%d", len(mod.LeftMacroBoxes), len(mod.RightMacroBoxes))
	}
	if len(mod.LeftMicroDeletions) != 2 {
		t.Fatalf("expected 2 micro deleted words (brown, jumps), got %d", len(mod.LeftMicroDeletions))
	}
	if len(mod.RightMicroAdditions) != 2 {
		t.Fatalf("expected 2 micro added words (red, leaps), got %d", len(mod.RightMicroAdditions))
	}
}

func TestCompare_DeletionTargetInterpolationAndHeaderFooter(t *testing.T) {
	oldDoc := model.Document{
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("old", 1, 0, 40, "Page 1 of 10"),
				makeBlock("old", 1, 1, 100, "Anchor paragraph above deleted text."),
				makeBlock("old", 1, 2, 200, "This paragraph will be removed completely."),
				makeBlock("old", 1, 3, 300, "Anchor paragraph below deleted text."),
			}),
		},
	}
	newDoc := model.Document{
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("new", 1, 0, 40, "Page 1 of 11"),
				makeBlock("new", 1, 1, 100, "Anchor paragraph above deleted text."),
				makeBlock("new", 1, 2, 200, "Anchor paragraph below deleted text."),
			}),
		},
	}

	res, err := Compare(oldDoc, newDoc, Options{Now: fixedTime})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}
	if res.Scorecard.Modifications != 1 || res.Scorecard.Deletions != 1 || res.Scorecard.Additions != 0 {
		t.Fatalf("Scorecard = %+v, want Modifications=1 (header) Deletions=1 Additions=0", res.Scorecard)
	}
	del := res.Spreads[0].Deletions[0]
	if !del.HasRightTarget {
		t.Fatalf("expected right-page hairline target on paired spread")
	}
	// Interpolated Y should sit cleanly between the upper (106) and lower (206) anchors on the right page.
	if del.RightTargetY < 100 || del.RightTargetY > 212 {
		t.Fatalf("RightTargetY = %v, expected between 100 and 212", del.RightTargetY)
	}
}

func TestAlignPages_InsertDeleteAndHeavyEdit(t *testing.T) {
	pA := makePage(1, []model.TextBlock{makeBlock("o", 1, 0, 80, "Alpha chapter introduction and overview content")})
	pB := makePage(2, []model.TextBlock{makeBlock("o", 2, 0, 80, "Beta chapter architecture and core algorithms")})
	pC := makePage(3, []model.TextBlock{makeBlock("o", 3, 0, 80, "Gamma chapter benchmarks and evaluation metrics")})
	pX := makePage(2, []model.TextBlock{makeBlock("n", 2, 0, 80, "Brand new executive summary inserted page")})
	pD := makePage(3, []model.TextBlock{makeBlock("n", 3, 0, 80, "Delta appendix glossary and references")})
	pBEdited := makePage(2, []model.TextBlock{makeBlock("n", 2, 0, 80, "Completely rewritten second page with mostly fresh wording and algorithms")})

	tests := []struct {
		name      string
		oldPages  []model.Page
		newPages  []model.Page
		wantKinds []SpreadKind
	}{
		{
			name:      "mid-document insertion produces PAGE ADDED without shifting later pages",
			oldPages:  []model.Page{pA, pB, pC},
			newPages:  []model.Page{pA, pX, pB, pC},
			wantKinds: []SpreadKind{SpreadPaired, SpreadPageAdded, SpreadPaired, SpreadPaired},
		},
		{
			name:      "mid-document deletion produces PAGE DELETED",
			oldPages:  []model.Page{pA, pB, pC},
			newPages:  []model.Page{pA, pC},
			wantKinds: []SpreadKind{SpreadPaired, SpreadPageDeleted, SpreadPaired},
		},
		{
			name:      "simultaneous mid delete and trailing add produces 4 aligned spreads",
			oldPages:  []model.Page{pA, pB, pC},
			newPages:  []model.Page{pA, pC, pD},
			wantKinds: []SpreadKind{SpreadPaired, SpreadPageDeleted, SpreadPaired, SpreadPageAdded},
		},
		{
			name:      "heavily edited middle page stays paired side-by-side",
			oldPages:  []model.Page{pA, pB, pC},
			newPages:  []model.Page{pA, pBEdited, pC},
			wantKinds: []SpreadKind{SpreadPaired, SpreadPaired, SpreadPaired},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pairs := alignPages(tc.oldPages, tc.newPages)
			if len(pairs) != len(tc.wantKinds) {
				t.Fatalf("len(pairs) = %d, want %d", len(pairs), len(tc.wantKinds))
			}
			for i, want := range tc.wantKinds {
				if pairs[i].kind != want {
					t.Fatalf("spread %d kind = %v, want %v", i, pairs[i].kind, want)
				}
			}
		})
	}
}

func TestCompare_VisualAssetsAndConnectorsAndPageFilter(t *testing.T) {
	box := model.Rect{X: 100, Y: 200, Width: 150, Height: 100}
	oldAsset := model.VisualAsset{ID: "old:p1:a0", PageNumber: 1, Kind: model.AssetRasterImage, BBox: box, VisualDigest: "aaa"}
	newAssetChanged := model.VisualAsset{ID: "new:p1:a0", PageNumber: 1, Kind: model.AssetRasterImage, BBox: box, VisualDigest: "bbb"}
	newAssetAdded := model.VisualAsset{ID: "new:p1:a1", PageNumber: 1, Kind: model.AssetVectorGroup, BBox: model.Rect{X: 300, Y: 400, Width: 80, Height: 80}, VisualDigest: "ccc"}

	oldDoc := model.Document{Pages: []model.Page{
		makePage(1, nil, oldAsset),
		makePage(2, []model.TextBlock{makeBlock("old", 2, 0, 80, "Unchanged page two")}),
	}}
	newDoc := model.Document{Pages: []model.Page{
		makePage(1, nil, newAssetChanged, newAssetAdded),
		makePage(2, []model.TextBlock{makeBlock("new", 2, 0, 80, "Unchanged page two")}),
	}}

	res, err := Compare(oldDoc, newDoc, Options{Now: fixedTime})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}
	if res.Scorecard.VisualAssetChanges != 2 {
		t.Fatalf("VisualAssetChanges = %d, want 2", res.Scorecard.VisualAssetChanges)
	}
	badges := map[string]bool{}
	for _, ac := range res.Spreads[0].AssetChanges {
		badges[ac.Badge] = true
	}
	if !badges["IMG CHANGED"] || !badges["IMG ADDED"] {
		t.Fatalf("expected IMG CHANGED and IMG ADDED, got %+v", badges)
	}
	if len(res.Spreads[0].Connectors) != 1 {
		t.Fatalf("expected 1 gutter connector for IMG CHANGED, got %d", len(res.Spreads[0].Connectors))
	}
	conn := res.Spreads[0].Connectors[0]
	if conn.LeftX <= box.Right() || conn.LeftX > box.Right()+10 {
		t.Fatalf("connector LeftX = %v, want just past left asset right edge (%v)", conn.LeftX, box.Right())
	}
	if conn.RightX >= box.X || conn.RightX < box.X-10 {
		t.Fatalf("connector RightX = %v, want just before right asset left edge (%v)", conn.RightX, box.X)
	}

	// Page filter selecting only spread 2 should yield 0 changes in scorecard.
	filtered, err := Compare(oldDoc, newDoc, Options{PageRange: NewPageSet([]int{2}), Now: fixedTime})
	if err != nil {
		t.Fatalf("filtered Compare failed: %v", err)
	}
	if len(filtered.Spreads) != 1 || filtered.Spreads[0].SpreadIndex != 2 || filtered.Scorecard.TotalChanges() != 0 {
		t.Fatalf("unexpected filtered result: %+v", filtered)
	}

	// Page filter selecting zero existing spreads must return ErrEmptyPageSelection.
	_, err = Compare(oldDoc, newDoc, Options{PageRange: NewPageSet([]int{99}), Now: fixedTime})
	if !errors.Is(err, ErrEmptyPageSelection) {
		t.Fatalf("expected ErrEmptyPageSelection, got %v", err)
	}
}

func TestCompare_Scale200PagesPerformance(t *testing.T) {
	// SC-009: 200-page document comparison completes reliably and quickly.
	const numPages = 200
	oldPages := make([]model.Page, numPages)
	newPages := make([]model.Page, numPages)
	for i := 0; i < numPages; i++ {
		pNum := i + 1
		txt := fmt.Sprintf("Page %d standard body content with semantic tokens for diff benchmarking.", pNum)
		oldPages[i] = makePage(pNum, []model.TextBlock{makeBlock("old", pNum, 0, 100, txt)})
		if pNum%25 == 0 {
			txt = fmt.Sprintf("Page %d revised body content with updated tokens for diff benchmarking.", pNum)
		}
		newPages[i] = makePage(pNum, []model.TextBlock{makeBlock("new", pNum, 0, 100, txt)})
	}

	start := time.Now()
	res, err := Compare(model.Document{Pages: oldPages}, model.Document{Pages: newPages}, Options{Now: fixedTime})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("200-page Compare failed: %v", err)
	}
	if len(res.Spreads) != numPages || res.Scorecard.Modifications != 8 {
		t.Fatalf("spreads=%d mods=%d, want 200 and 8", len(res.Spreads), res.Scorecard.Modifications)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("200-page Compare took %v, expected < 2s", elapsed)
	}
}

func TestCompare_PageNumberDoesNotCreateFalseCrossSpreadAnchor(t *testing.T) {
	// Reproduces the bug where a unique 1-digit page number ("3") on a newly inserted
	// page exact-matched "3" on a later aligned spread, splitting 98%-identical paragraphs
	// into separate hunks (full deletion + full addition instead of word-level modification).
	oldDoc := model.Document{
		Pages: []model.Page{
			makePage(3, []model.TextBlock{
				makeBlock("old", 3, 0, 60, "1 Introduzione"),
				makeBlock("old", 3, 1, 140, "La Digital Forensics rappresenta evoluzione naturale della Computer Forensics [1] e formalizza metodi scientifici [2]."),
				makeBlock("old", 3, 2, 740, "3"),
			}),
		},
	}
	newDoc := model.Document{
		Pages: []model.Page{
			makePage(3, []model.TextBlock{
				makeBlock("new", 3, 0, 60, "1 Introduzione"),
				makeBlock("new", 3, 1, 140, "Brand new motivation and project work objectives inserted on a new page."),
				makeBlock("new", 3, 2, 740, "3"),
			}),
			makePage(6, []model.TextBlock{
				makeBlock("new", 6, 0, 60, "2 Stato dell'arte"),
				makeBlock("new", 6, 1, 140, "La Digital Forensics rappresenta evoluzione naturale della Computer Forensics [3] e formalizza metodi scientifici [4]."),
				makeBlock("new", 6, 2, 740, "6"),
			}),
		},
	}

	res, err := Compare(oldDoc, newDoc, Options{Now: fixedTime})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}
	if len(res.Spreads) != 2 || res.Spreads[0].Kind != SpreadPageAdded || res.Spreads[1].Kind != SpreadPaired {
		t.Fatalf("expected [PAGE ADDED, Paired], got %+v", res.Spreads)
	}

	paired := res.Spreads[1]
	if len(paired.Modifications) != 1 {
		t.Fatalf("expected 1 word-level modification on paired spread (only [1]->[3] and [2]->[4]), got mods=%d dels=%d adds=%d",
			len(paired.Modifications), len(paired.Deletions), len(paired.Additions))
	}
	mod := paired.Modifications[0]
	if len(mod.LeftMicroDeletions) != 2 || len(mod.RightMicroAdditions) != 2 {
		t.Fatalf("expected 2 micro deletions and 2 micro additions, got left=%d right=%d",
			len(mod.LeftMicroDeletions), len(mod.RightMicroAdditions))
	}
}

func TestCompare_SameSpreadBlocksReconciledAcrossReorderedChapterAnchors(t *testing.T) {
	// Old page 1 and new page 2 share high similarity so alignPages pairs them together
	// (leaving new page 1 as PAGE ADDED), while movedBlock moves from old page 1 (bottom)
	// up to new page 1 (an earlier spread) creating a cross-spread LCS anchor.
	movedBlock := "This long methodology block originally sat on old page one and moved up onto the new page one."
	oldDoc := model.Document{
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("old", 1, 0, 100, "La Digital Forensics rappresenta evoluzione naturale della Computer Forensics [1] e formalizza metodi scientifici [2]."),
				makeBlock("old", 1, 1, 220, movedBlock),
				makeBlock("old", 1, 2, 340, "Additional shared body text keeping old page one aligned directly with new page two."),
			}),
		},
	}
	newDoc := model.Document{
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("new", 1, 0, 100, "Brand new introduction paragraph added on page one of the updated document."),
				makeBlock("new", 1, 1, 220, movedBlock),
			}),
			makePage(2, []model.TextBlock{
				makeBlock("new", 2, 0, 100, "La Digital Forensics rappresenta evoluzione naturale della Computer Forensics [3] e formalizza metodi scientifici [4]."),
				makeBlock("new", 2, 1, 220, "Additional shared body text keeping old page one aligned directly with new page two."),
			}),
		},
	}

	res, err := Compare(oldDoc, newDoc, Options{Now: fixedTime})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}

	foundMod := false
	for _, sp := range res.Spreads {
		if sp.Kind == SpreadPaired && len(sp.Modifications) == 1 {
			m := sp.Modifications[0]
			if len(m.LeftMicroDeletions) == 2 && len(m.RightMicroAdditions) == 2 {
				foundMod = true
			}
		}
	}
	if !foundMod {
		t.Fatalf("expected same-spread paragraph to be reconciled as a 2-word Modification, got spreads: %+v", res.Spreads)
	}
}

func TestAlignPages_HeadingBoostPrefersMatchingChapterHeading(t *testing.T) {
	makeHeadingBlock := func(side string, pNum int, heading string) model.TextBlock {
		b := makeBlock(side, pNum, 0, 50, heading)
		b.Lines[0].FontSize = 18 // larger than 12pt body font
		return b
	}

	oldPage := makePage(1, []model.TextBlock{
		makeHeadingBlock("old", 1, "1.1 Digital Forensics Methodology"),
		makeBlock("old", 1, 1, 100, "Original concise overview text describing the initial laboratory scope.", "Second line of body prose.", "Third line of body prose."),
	})
	// Candidate 1 has completely different heading and slight generic word overlap.
	unrelatedNew := makePage(1, []model.TextBlock{
		makeHeadingBlock("new", 1, "1.1 Project Background"),
		makeBlock("new", 1, 1, 100, "Completely fresh introduction describing the initial corporate context.", "Different second line.", "Different third line."),
	})
	// Candidate 2 has the matching renumbered heading ("2.1 Digital Forensics Methodology") and rewritten body.
	rewrittenSameChapter := makePage(2, []model.TextBlock{
		makeHeadingBlock("new", 2, "2.1 Digital Forensics Methodology"),
		makeBlock("new", 2, 1, 100, "Rewritten thorough explanation detailing forensic acquisition procedures.", "Fresh second line here.", "Fresh third line here."),
	})

	pairs := alignPages([]model.Page{oldPage}, []model.Page{unrelatedNew, rewrittenSameChapter})
	if len(pairs) != 2 || pairs[0].kind != SpreadPageAdded || pairs[1].kind != SpreadPaired {
		t.Fatalf("expected heading boost to pair oldPage with rewrittenSameChapter (page 2), got %+v", pairs)
	}
}

func TestCompare_PageNumberFooterDoesNotOutvoteReflowedParagraph(t *testing.T) {
	// Regression test: when a multi-word paragraph reflows from Page 1 past the
	// page-number footer ("1") onto a newly added later page, unweighted LIS picked
	// the 1-character footer "1" over the 20-word paragraph, causing false deletion
	// and addition highlights on the unchanged paragraph.
	reflowed := "All regression tests remain green and the final vector document preserves complete fidelity across accented characters and rotated pages."
	sharedIntro := "This introductory executive summary remains anchored at the top of page one across both document revisions."
	sharedTable := "Platform compatibility matrix verified across Linux, macOS, and Windows without any external runtime binary dependencies."

	oldDoc := model.Document{
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("old", 1, 0, 100, sharedIntro),
				makeBlock("old", 1, 1, 180, sharedTable),
				makeBlock("old", 1, 2, 300, "3 Final Conclusions"),
				makeBlock("old", 1, 3, 340, reflowed),
				makeBlock("old", 1, 4, 740, "1"),
			}),
		},
	}
	newDoc := model.Document{
		Pages: []model.Page{
			makePage(1, []model.TextBlock{
				makeBlock("new", 1, 0, 100, sharedIntro),
				makeBlock("new", 1, 1, 180, sharedTable),
				makeBlock("new", 1, 2, 740, "1"),
			}),
			makePage(2, []model.TextBlock{
				makeBlock("new", 2, 0, 100, "3 Appendix A: Newly Inserted Landscape Schematic"),
				makeBlock("new", 2, 1, 160, "Brand new landscape page inserted in the middle of the revision."),
				makeBlock("new", 2, 2, 560, "2"),
			}),
			makePage(3, []model.TextBlock{
				makeBlock("new", 3, 0, 100, "4 Final Conclusions"),
				makeBlock("new", 3, 1, 140, reflowed),
				makeBlock("new", 3, 2, 740, "3"),
			}),
		},
	}

	res, err := Compare(oldDoc, newDoc, Options{Now: fixedTime})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}
	if res.Spreads[0].Kind != SpreadPaired {
		t.Fatalf("spread 1 kind = %v, want paired", res.Spreads[0].Kind)
	}

	// Page 1 spread must NOT mark the reflowed paragraph (Y=340) or footer "1" (Y=740) as deleted.
	for _, del := range res.Spreads[0].Deletions {
		if del.LeftMarginSpan.MinY >= 335 && del.LeftMarginSpan.MinY <= 355 {
			t.Fatalf("spread 1 falsely marked reflowed paragraph as deleted (outvoted by footer '1'): %+v", del)
		}
		if del.LeftMarginSpan.MinY >= 735 {
			t.Fatalf("spread 1 falsely marked unchanged footer '1' as deleted: %+v", del)
		}
	}
	// Page 3 spread must NOT mark the unchanged reflowed paragraph (Y=140) as an addition.
	p3 := res.Spreads[len(res.Spreads)-1]
	for _, add := range p3.Additions {
		if add.MarginSpan.MinY >= 135 && add.MarginSpan.MinY <= 155 {
			t.Fatalf("spread 3 falsely marked unchanged reflowed paragraph as an Addition: %+v", add)
		}
	}
}
