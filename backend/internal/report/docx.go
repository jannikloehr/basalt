package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/jpeg" // logo formats
	_ "image/png"
	"io"
	"strings"
)

// DOCX writes a Word document (OOXML) with styles, header (logo,
// organisation, classification), footer (page x of y) and tables.
func DOCX(w io.Writer, d *Dokument) error {
	zw := zip.NewWriter(w)
	farbe := d.Branding.farbe()
	hasLogo := len(d.Branding.Logo) > 0
	logoExt := "png"
	if d.Branding.LogoMime == "image/jpeg" {
		logoExt = "jpeg"
	}

	files := map[string]string{
		"[Content_Types].xml":          contentTypes,
		"_rels/.rels":                  rootRels,
		"word/_rels/document.xml.rels": documentRels,
		"word/styles.xml":              strings.Replace(fmt.Sprintf(stylesXML, farbe), `w:val="de-DE"`, `w:val="`+d.R().WordLang+`"`, 1),
		"word/settings.xml":            settingsXML,
		"word/header1.xml":             headerXML(d, hasLogo),
		"word/footer1.xml":             footerXML(d),
		"word/document.xml":            documentXML(d, farbe),
		"docProps/core.xml":            coreXML(d),
	}
	if hasLogo {
		files["word/_rels/header1.xml.rels"] = fmt.Sprintf(headerRels, logoExt)
	}
	order := []string{"[Content_Types].xml", "_rels/.rels", "docProps/core.xml", "word/document.xml", "word/styles.xml", "word/settings.xml",
		"word/header1.xml", "word/footer1.xml", "word/_rels/document.xml.rels"}
	if hasLogo {
		order = append(order, "word/_rels/header1.xml.rels")
	}
	for _, name := range order {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, files[name]); err != nil {
			return err
		}
	}
	if hasLogo {
		f, err := zw.Create("word/media/logo." + logoExt)
		if err != nil {
			return err
		}
		if _, err := f.Write(d.Branding.Logo); err != nil {
			return err
		}
	}
	return zw.Close()
}

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(stripInvalidXML(s)))
	return b.String()
}

// stripInvalidXML removes characters not allowed in XML 1.0.
func stripInvalidXML(s string) string {
	return strings.Map(func(r rune) rune {
		if r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			return r
		}
		return -1
	}, s)
}

// run renders text; line breaks become <w:br/>.
func run(text string, bold bool, color string) string {
	var rpr strings.Builder
	if bold || color != "" {
		rpr.WriteString("<w:rPr>")
		if bold {
			rpr.WriteString("<w:b/>")
		}
		if color != "" {
			rpr.WriteString(`<w:color w:val="` + color + `"/>`)
		}
		rpr.WriteString("</w:rPr>")
	}
	parts := strings.Split(text, "\n")
	var b strings.Builder
	b.WriteString("<w:r>" + rpr.String())
	for i, p := range parts {
		if i > 0 {
			b.WriteString("<w:br/>")
		}
		b.WriteString(`<w:t xml:space="preserve">` + esc(p) + "</w:t>")
	}
	b.WriteString("</w:r>")
	return b.String()
}

func para(style, text string) string {
	ppr := ""
	if style != "" {
		ppr = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
	}
	return "<w:p>" + ppr + run(text, false, "") + "</w:p>"
}

func documentXML(d *Dokument, farbe string) string {
	tw := tableWidth
	if d.Querformat {
		tw = tableWidthQuer
	}
	var b strings.Builder
	b.WriteString(xmlHeader + `<w:document ` + wNS + `><w:body>`)
	// Title block
	b.WriteString(para("Title", strings.TrimSpace(d.Kennung+" "+d.Titel)))
	meta := d.R().Verbund + ": " + d.Verbund
	if d.Branding.Organisation != "" {
		meta = d.Branding.Organisation + " · " + meta
	}
	b.WriteString(para("Subtitle", meta))
	b.WriteString(para("Meta", d.R().ErstelltAm+" "+d.Zeitpunkt(d.Erstellt)+" "+d.R().Durch+" "+d.ErstelltVon))
	for i, a := range d.Abschnitte {
		if a.Seitenumbruch && i > 0 {
			b.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)
		}
		if a.Titel != "" {
			b.WriteString(para("Heading1", a.Titel))
		}
		for _, p := range a.Absaetze {
			b.WriteString(para("", p))
		}
		if len(a.Kennzahlen) > 0 {
			rows := [][]Zelle{}
			for _, k := range a.Kennzahlen {
				rows = append(rows, []Zelle{{Text: k.Titel}, {Text: k.Wert, Ton: k.Ton, Fett: true}, {Text: k.Hinweis}})
			}
			b.WriteString(table(Tabelle{Spalten: []string{"Kennzahl", "Wert", "Hinweis"}, Breiten: []int{4, 2, 5}, Zeilen: rows}, farbe, tw))
		}
		if len(a.Balken) > 0 {
			rows := [][]Zelle{}
			for _, bal := range a.Balken {
				rows = append(rows, []Zelle{{Text: bal.Titel}, {Text: balkenText(bal), Fett: true}})
			}
			b.WriteString(table(Tabelle{Spalten: []string{"Bereich", "Stand"}, Breiten: []int{6, 4}, Zeilen: rows}, farbe, tw))
		}
		for _, g := range a.Grafiken {
			if g.Hinweis != "" {
				b.WriteString(para("Meta", g.Hinweis))
			}
		}
		for _, t := range a.Tabellen {
			if t.NurDaten {
				continue // data exports only (XLSX, CSV)
			}
			if t.Titel != "" && t.Titel != a.Titel {
				b.WriteString(para("Heading2", t.Titel))
			}
			b.WriteString(table(t, farbe, tw))
		}
	}
	// A4, margins 2 cm, header/footer references.
	pgSz := `<w:pgSz w:w="11906" w:h="16838"/>`
	if d.Querformat {
		pgSz = `<w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/>`
	}
	b.WriteString(`<w:sectPr><w:headerReference w:type="default" r:id="rIdHeader"/><w:footerReference w:type="default" r:id="rIdFooter"/>` +
		pgSz + `<w:pgMar w:top="1418" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr>`)
	b.WriteString(`</w:body></w:document>`)
	return b.String()
}

func balkenText(b Balken) string {
	if b.Text != "" {
		return b.Text
	}
	sum := 0.0
	for _, a := range b.Anteile {
		sum += a.Wert
	}
	return fmt.Sprintf("%.0f %%", sum)
}

const (
	tableWidth     = 9638  // text width in twips (A4 portrait minus 2×2 cm)
	tableWidthQuer = 14570 // A4 landscape minus 2×2 cm
)

func table(t Tabelle, farbe string, tableWidth int) string {
	if len(t.Spalten) == 0 {
		return ""
	}
	widths := make([]int, len(t.Spalten))
	sum := 0
	if len(t.Breiten) == len(t.Spalten) {
		for _, w := range t.Breiten {
			sum += w
		}
	}
	for i := range widths {
		if sum > 0 {
			widths[i] = t.Breiten[i] * tableWidth / sum
		} else {
			widths[i] = tableWidth / len(widths)
		}
	}
	mindestbreiten(widths, t.Spalten, tableWidth)
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="Tabelle"/><w:tblW w:w="` + fmt.Sprint(tableWidth) + `" w:type="dxa"/><w:tblLayout w:type="fixed"/></w:tblPr><w:tblGrid>`)
	for _, w := range widths {
		b.WriteString(`<w:gridCol w:w="` + fmt.Sprint(w) + `"/>`)
	}
	b.WriteString(`</w:tblGrid>`)
	// Header row repeats on every page.
	b.WriteString(`<w:tr><w:trPr><w:cantSplit/><w:tblHeader/></w:trPr>`)
	for i, s := range t.Spalten {
		b.WriteString(cell(widths[i], s, "F0F2F3", "1C2329", true))
	}
	b.WriteString(`</w:tr>`)
	for _, z := range t.Zeilen {
		b.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
		for i := range t.Spalten {
			c := Zelle{}
			if i < len(z) {
				c = z[i]
			}
			fill, color := c.Ton.Hex()
			b.WriteString(cell(widths[i], c.Text, fill, color, c.Fett || c.Ton != TonKein))
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>` + para("", ""))
	return b.String()
}

func cell(width int, text, fill, color string, bold bool) string {
	shd := ""
	if fill != "" {
		shd = `<w:shd w:val="clear" w:color="auto" w:fill="` + fill + `"/>`
	}
	return `<w:tc><w:tcPr><w:tcW w:w="` + fmt.Sprint(width) + `" w:type="dxa"/>` + shd + `</w:tcPr>` +
		`<w:p><w:pPr><w:pStyle w:val="TabellenText"/></w:pPr>` + run(text, bold, color) + `</w:p></w:tc>`
}

func headerXML(d *Dokument, hasLogo bool) string {
	var b strings.Builder
	b.WriteString(xmlHeader + `<w:hdr ` + wNS + ` ` + drawingNS + `>`)
	b.WriteString(`<w:p><w:pPr><w:pStyle w:val="Header"/><w:tabs><w:tab w:val="right" w:pos="9638"/></w:tabs></w:pPr>`)
	if hasLogo {
		b.WriteString(logoDrawing(d.Branding.Logo))
		b.WriteString(`<w:r><w:t xml:space="preserve">  </w:t></w:r>`)
	}
	b.WriteString(run(d.Branding.Organisation, true, ""))
	b.WriteString(`<w:r><w:tab/></w:r>`)
	if d.Branding.Einstufung != "" {
		b.WriteString(run(d.R().Einstufung+": "+d.Branding.Einstufung, true, "C92A2A"))
	}
	b.WriteString(`</w:p></w:hdr>`)
	return b.String()
}

// logoDrawing embeds the logo inline with a height of 1.2 cm.
func logoDrawing(img []byte) string {
	const heightEMU = 432000
	widthEMU := heightEMU * 3
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(img)); err == nil && cfg.Height > 0 {
		widthEMU = heightEMU * cfg.Width / cfg.Height
	}
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/><wp:docPr id="1" name="Logo"/>`+
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:nvPicPr><pic:cNvPr id="0" name="logo"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip r:embed="rIdLogo"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic>`+
		`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`, widthEMU, heightEMU, widthEMU, heightEMU)
}

func footerXML(d *Dokument) string {
	left := d.Branding.Fusszeile
	if left == "" {
		left = strings.TrimSpace(d.Kennung + " " + d.Titel)
	}
	field := func(instr string) string {
		return `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> ` + instr +
			` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>1</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
	}
	return xmlHeader + `<w:ftr ` + wNS + `><w:p><w:pPr><w:pStyle w:val="Footer"/><w:tabs><w:tab w:val="right" w:pos="9638"/></w:tabs></w:pPr>` +
		run(left, false, "") + `<w:r><w:tab/></w:r>` + run(d.R().Seite+" ", false, "") + field("PAGE") + run(" "+d.R().SeiteVon+" ", false, "") + field("NUMPAGES") +
		`</w:p></w:ftr>`
}

func coreXML(d *Dokument) string {
	return xmlHeader + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
		`<dc:title>` + esc(strings.TrimSpace(d.Kennung+" "+d.Titel)) + `</dc:title><dc:subject>` + esc(d.Verbund) + `</dc:subject><dc:creator>Grisma</dc:creator>` +
		`<dcterms:created xsi:type="dcterms:W3CDTF">` + d.Erstellt.UTC().Format("2006-01-02T15:04:05Z") + `</dcterms:created></cp:coreProperties>`
}

const (
	xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	wNS       = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	drawingNS = `xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"`

	contentTypes = xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
		`<Override PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"/>` +
		`<Override PartName="/word/header1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"/>` +
		`<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>`

	rootRels = xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`

	documentRels = xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
		`<Relationship Id="rIdSettings" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings" Target="settings.xml"/>` +
		`<Relationship Id="rIdHeader" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header1.xml"/>` +
		`<Relationship Id="rIdFooter" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/></Relationships>`

	// Settings: current Word layout (without it Word opens the file in
	// "compatibility mode" of Word 2007), German proofing, field update.
	settingsXML = xmlHeader + `<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:defaultTabStop w:val="709"/><w:characterSpacingControl w:val="doNotCompress"/>` +
		`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/>` +
		`<w:compatSetting w:name="overrideTableStyleFontSizeAndJustification" w:uri="http://schemas.microsoft.com/office/word" w:val="1"/>` +
		`<w:compatSetting w:name="enableOpenTypeFeatures" w:uri="http://schemas.microsoft.com/office/word" w:val="1"/>` +
		`<w:compatSetting w:name="doNotFlipMirrorIndents" w:uri="http://schemas.microsoft.com/office/word" w:val="1"/></w:compat>` +
		`</w:settings>`

	headerRels = xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rIdLogo" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/logo.%s"/></Relationships>`

	// Styles: ink headings, grisma-grey rules; the brand colour only as the
	// rule under the title block (same look as the PDF).
	stylesXML = xmlHeader + `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:cs="Arial"/><w:sz w:val="20"/><w:lang w:val="de-DE"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="264" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:pPr><w:spacing w:after="80"/></w:pPr><w:rPr><w:b/><w:color w:val="1C2329"/><w:sz w:val="42"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Subtitle"><w:name w:val="Subtitle"/><w:basedOn w:val="Normal"/><w:rPr><w:sz w:val="24"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Meta"><w:name w:val="Meta"/><w:basedOn w:val="Normal"/><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="18" w:space="8" w:color="%s"/></w:pBdr><w:spacing w:after="360"/></w:pPr><w:rPr><w:color w:val="55616C"/><w:sz w:val="18"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:color w:val="1C2329"/><w:sz w:val="28"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="1"/></w:pPr><w:rPr><w:b/><w:sz w:val="24"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="TabellenText"><w:name w:val="Tabellentext"/><w:basedOn w:val="Normal"/><w:pPr><w:spacing w:after="0"/></w:pPr><w:rPr><w:sz w:val="17"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Header"><w:name w:val="header"/><w:basedOn w:val="Normal"/><w:rPr><w:sz w:val="18"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Footer"><w:name w:val="footer"/><w:basedOn w:val="Normal"/><w:rPr><w:color w:val="55616C"/><w:sz w:val="16"/></w:rPr></w:style>` +
		`<w:style w:type="table" w:styleId="Tabelle"><w:name w:val="Tabelle"/><w:tblPr><w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="9AA3AB"/><w:left w:val="nil"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="E4E7EA"/><w:right w:val="nil"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="E4E7EA"/><w:insideV w:val="nil"/></w:tblBorders>` +
		`<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="80" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="80" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
		`</w:styles>`
)

// mindestbreiten widens columns whose header would break inside a word
// ("Anforder-ungen") and takes the space from the widest columns. Header
// text is 8.5 pt bold Arial: about 105 twips per character plus padding.
func mindestbreiten(widths []int, spalten []string, gesamt int) {
	const proZeichen, rand = 105, 200
	min := make([]int, len(widths))
	summeMin := 0
	for i, s := range spalten {
		laengstes := 0
		for _, wort := range strings.Fields(s) {
			laengstes = max(laengstes, len([]rune(wort)))
		}
		min[i] = laengstes*proZeichen + rand
		summeMin += min[i]
	}
	if summeMin > gesamt {
		return // too many columns: keep the proportions
	}
	for {
		fehlt := 0
		for i := range widths {
			if widths[i] < min[i] {
				fehlt += min[i] - widths[i]
				widths[i] = min[i]
			}
		}
		if fehlt == 0 {
			return
		}
		// Take the missing width from the columns above their minimum.
		frei := 0
		for i := range widths {
			frei += widths[i] - min[i]
		}
		if frei <= 0 {
			return
		}
		rest := fehlt
		for i := range widths {
			if d := widths[i] - min[i]; d > 0 {
				abzug := fehlt * d / frei
				widths[i] -= abzug
				rest -= abzug
			}
		}
		for i := range widths {
			if rest <= 0 {
				break
			}
			if widths[i] > min[i] {
				widths[i]--
				rest--
			}
		}
	}
}
