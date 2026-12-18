package testpdf

import "fmt"

func line(y float64, text string) TextItem { return TextItem{X: 72, Y: y, FontSize: 12, Text: text} }

// OverflowPair moves the last passage to a trailing sheet, optionally editing
// its middle word or adding a separate section beneath it.
func OverflowPair(edited, section bool) (DocumentSpec, DocumentSpec) {
	lead := []TextItem{line(100, "A stable opening chapter with a distinctive introduction."), line(140, "The next chapter describes the material in detail."), line(180, "These lines keep the first sheet paired across both versions.")}
	tail := "Existing material continues through the green valley at dawn."
	old := DocumentSpec{Pages: []PageSpec{{Texts: append(lead, line(680, tail))}}}
	if edited {
		tail = "Existing material continues through the blue valley at dawn."
	}
	next := PageSpec{Texts: []TextItem{line(100, tail)}}
	if section {
		next.Texts = append(next.Texts, TextItem{X: 72, Y: 200, FontSize: 18, Text: "Appendix"}, line(240, "Independent findings about ocean travel."))
	}
	return old, DocumentSpec{Pages: []PageSpec{{Texts: lead}, next}}
}

// PaginationCascade produces 20 or 21 pages. The new sixth sheet contains
// only an existing passage, a linked note and the start of the numbered list.
func PaginationCascade(revised bool) DocumentSpec {
	var d DocumentSpec
	add := func(texts ...TextItem) {
		n := len(d.Pages) + 1
		texts = append(texts, TextItem{X: 490, Y: 765, FontSize: 10, Text: fmt.Sprint(n)})
		d.Pages = append(d.Pages, PageSpec{Texts: texts})
	}
	for n := 1; n <= 20; n++ {
		body := []TextItem{line(100, fmt.Sprintf("Section %d describes the details of survey %d.", n, n)), line(130, fmt.Sprintf("The results of sample %d are shown below for comparison.", n))}
		switch n {
		case 2:
			dest := 10
			if revised {
				dest++
			}
			body = append(body, line(200, fmt.Sprintf("Field notes .... %d", dest)), line(240, fmt.Sprintf("Results .... %d", dest+5)))
		case 5:
			passage := []TextItem{line(640, "This paragraph describes the first observation [1]."), {X: 72, Y: 730, FontSize: 9, Text: "[1] The sample was collected before sunrise."}}
			if revised {
				add(append(body, line(570, "We studied several unusual species during winter."), line(590, "The survey lasted through the following spring."))...)
				passage[0].Y = 100
				add(passage[0], line(140, "1. Prepare the collection kit."), line(160, "2. Label the sample containers."), passage[1])
				continue
			}
			body = append(body, line(570, "We studied birds during winter."))
			body = append(body, passage...)
		case 6:
			if !revised {
				body = append([]TextItem{line(45, "1. Prepare the collection kit."), line(65, "2. Label the sample containers.")}, body...)
			}
			body = append(body, line(180, "3. Record the time and place of each visit."), line(200, "4. Verify all readings against the original observations."), line(220, "5. Check every sample for signs of contamination."), line(240, "6. Document results in the field journal."))
		case 10:
			word := "tentative"
			if revised {
				word = "confirmed"
			}
			body = append(body, line(330, "The final assessment was "+word+" after review."))
		case 15:
			word := "Meanwhile"
			if revised {
				word += ","
			}
			body = append(body, line(410, word+" all observations were preserved."))
		}
		add(body...)
	}
	return d
}

// FiveEdits changes a title, reference, comma, quantity and note on separate lines.
func FiveEdits(revised bool) DocumentSpec {
	words := []string{"Observations", "23", "Next", "15", "wet"}
	if revised {
		words = []string{"Measurements", "24", "Next,", "16", "dry"}
	}
	return DocumentSpec{Pages: []PageSpec{{Texts: []TextItem{line(100, words[0]+" and notes .... 5"), line(160, "Appendix .... "+words[1]), line(270, words[2]+" we sampled the field."), line(340, "There were "+words[3]+" samples [1]."), {X: 72, Y: 735, FontSize: 9, Text: "[1] Conditions were " + words[4] + " throughout."}}}}}
}
