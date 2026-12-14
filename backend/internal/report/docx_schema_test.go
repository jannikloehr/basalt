package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"slices"
	"strings"
	"testing"
)

// Word refuses documents whose property elements are out of schema order
// ("unreadable content"), although every XML parser accepts them. The
// sequences below are those of ECMA-376 Part 1 (WordprocessingML).
var ooxmlReihenfolge = map[string][]string{
	"rPr":    strings.Fields("rStyle rFonts b bCs i iCs caps smallCaps strike dstrike outline shadow emboss imprint noProof snapToGrid vanish webHidden color spacing w kern position sz szCs highlight u effect bdr shd fitText vertAlign rtl cs em lang eastAsianLayout specVanish oMath"),
	"pPr":    strings.Fields("pStyle keepNext keepLines pageBreakBefore framePr widowControl numPr suppressLineNumbers pBdr shd tabs suppressAutoHyphens kinsoku wordWrap overflowPunct topLinePunct autoSpaceDE autoSpaceDN bidi adjustRightInd snapToGrid spacing ind contextualSpacing mirrorIndents suppressOverlap jc textDirection textAlignment textboxTightWrap outlineLvl divId cnfStyle rPr sectPr pPrChange"),
	"tcPr":   strings.Fields("cnfStyle tcW gridSpan hMerge vMerge tcBorders shd noWrap tcMar textDirection tcFitText vAlign hideMark"),
	"tblPr":  strings.Fields("tblStyle tblpPr tblOverlap bidiVisual tblStyleRowBandSize tblStyleColBandSize tblW jc tblCellSpacing tblInd tblBorders shd tblLayout tblCellMar tblLook tblCaption tblDescription"),
	"trPr":   strings.Fields("cnfStyle divId gridBefore gridAfter wBefore wAfter cantSplit trHeight tblHeader tblCellSpacing jc hidden"),
	"sectPr": strings.Fields("headerReference footerReference footnotePr endnotePr type pgSz pgMar paperSrc pgBorders lnNumType pgNumType cols formProt vAlign noEndnote titlePg textDirection bidi rtlGutter docGrid printerSettings"),
	"style":  strings.Fields("name aliases basedOn next link autoRedefine hidden uiPriority semiHidden unhideWhenUsed qFormat locked personal personalCompose personalReply rsid pPr rPr tblPr trPr tcPr tblStylePr"),
}

func TestDOCXSchemaReihenfolge(t *testing.T) {
	var b bytes.Buffer
	if err := DOCX(&b, testDoc(t)); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "word/") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		dec := xml.NewDecoder(bytes.NewReader(data))
		var stapel []string   // open elements
		var kinder [][]string // children seen per open element
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			switch e := tok.(type) {
			case xml.StartElement:
				if len(kinder) > 0 {
					kinder[len(kinder)-1] = append(kinder[len(kinder)-1], e.Name.Local)
				}
				stapel = append(stapel, e.Name.Local)
				kinder = append(kinder, nil)
			case xml.EndElement:
				name, seq := stapel[len(stapel)-1], kinder[len(kinder)-1]
				stapel, kinder = stapel[:len(stapel)-1], kinder[:len(kinder)-1]
				ord, ok := ooxmlReihenfolge[name]
				if !ok {
					continue
				}
				letzte := -1
				for _, c := range seq {
					i := slices.Index(ord, c)
					if i < 0 {
						t.Errorf("%s: <%s> has unknown child <%s>", f.Name, name, c)
						continue
					}
					if i < letzte {
						t.Errorf("%s: <%s> children out of schema order: %v", f.Name, name, seq)
						break
					}
					letzte = i
				}
			}
		}
	}
}
