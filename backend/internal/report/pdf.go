package report

import (
	"bytes"
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

//go:embed templates/*.html
var templates embed.FS

var funcs = template.FuncMap{
	"bg": func(t Ton) template.CSS {
		h, _ := t.Hex()
		if h == "" {
			return ""
		}
		return template.CSS("background:#" + h)
	},
	"fg": func(t Ton) template.CSS {
		_, k := t.Hex()
		if k == "" {
			return ""
		}
		return template.CSS("color:#" + k + ";font-weight:600")
	},
	"bar": func(a Anteil) template.CSS {
		_, k := a.Ton.Hex()
		return template.CSS(fmt.Sprintf("width:%.2f%%;background:#%s", max(0, min(100, a.Wert)), k))
	},
	"width": func(t Tabelle, i int) template.CSS {
		if len(t.Breiten) != len(t.Spalten) {
			return ""
		}
		sum := 0
		for _, b := range t.Breiten {
			sum += b
		}
		if sum == 0 {
			return ""
		}
		return template.CSS(fmt.Sprintf("width:%.1f%%", float64(t.Breiten[i])*100/float64(sum)))
	},
	"cell": func(z []Zelle, i int) Zelle {
		if i < len(z) {
			return z[i]
		}
		return Zelle{}
	},
	"lines": func(s string) []string { return strings.Split(s, "\n") },
	"date":  func(t time.Time) string { return t.Format("02.01.2006 15:04") },
}

var tmpl = template.Must(template.New("").Funcs(funcs).ParseFS(templates, "templates/*.html"))

type htmlData struct {
	*Dokument
	Farbe   template.CSS
	LogoURI template.URL
}

func renderHTML(d *Dokument, name string) ([]byte, error) {
	data := htmlData{Dokument: d, Farbe: template.CSS("#" + d.Branding.farbe())}
	if len(d.Branding.Logo) > 0 && (d.Branding.LogoMime == "image/png" || d.Branding.LogoMime == "image/jpeg") {
		// Data URI: the renderer has no network access and needs no files.
		data.LogoURI = template.URL("data:" + d.Branding.LogoMime + ";base64," + base64.StdEncoding.EncodeToString(d.Branding.Logo))
	}
	var b bytes.Buffer
	if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// HTML renders the printable HTML (useful for previews and tests).
func HTML(d *Dokument) ([]byte, error) { return renderHTML(d, "report.html") }

// Gotenberg converts HTML to PDF via a Gotenberg instance (Chromium).
type Gotenberg struct {
	URL    string
	Client *http.Client
}

var ErrNoPDF = errors.New("report: PDF rendering is not configured (GRC_GOTENBERG_URL)")

const maxPDF = 50 << 20

func (g *Gotenberg) PDF(ctx context.Context, w io.Writer, d *Dokument) error {
	if g == nil || g.URL == "" {
		return ErrNoPDF
	}
	index, err := renderHTML(d, "report.html")
	if err != nil {
		return err
	}
	header, err := renderHTML(d, "header.html")
	if err != nil {
		return err
	}
	footer, err := renderHTML(d, "footer.html")
	if err != nil {
		return err
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for name, content := range map[string][]byte{"index.html": index, "header.html": header, "footer.html": footer} {
		fw, err := mw.CreateFormFile("files", name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(content); err != nil {
			return err
		}
	}
	pw, ph := "8.27", "11.69" // A4 in inches
	if d.Querformat {
		pw, ph = ph, pw
	}
	for k, v := range map[string]string{
		"paperWidth": pw, "paperHeight": ph,
		"marginTop": "0.9", "marginBottom": "0.7", "marginLeft": "0.6", "marginRight": "0.6",
		"printBackground": "true", "preferCssPageSize": "false",
		"metadata": fmt.Sprintf(`{"Title":%q,"Creator":"Basalt","Subject":%q}`, d.Titel, d.Verbund),
	} {
		if err := mw.WriteField(k, v); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(g.URL, "/")+"/forms/chromium/convert/html", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 65 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("report: gotenberg: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("report: gotenberg returned %d: %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
	n, err := io.Copy(w, io.LimitReader(res.Body, maxPDF+1))
	if err == nil && n > maxPDF {
		return errors.New("report: PDF too large")
	}
	return err
}
