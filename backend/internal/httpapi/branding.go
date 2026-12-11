package httpapi

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg" // logo formats
	_ "image/png"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

type BrandingDTO struct {
	Organisation string  `json:"organisation"`
	Primaerfarbe string  `json:"primaerfarbe"`
	Fusszeile    string  `json:"fusszeile"`
	Einstufung   string  `json:"einstufung"`
	Logo         *string `json:"logo"` // data URI for preview; null = none
}

var hexFarbe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (s *Server) getBranding(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := BrandingDTO{Primaerfarbe: "#3044AF", Einstufung: "Intern"}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		b, err := q.GetBranding(r.Context(), sc.TenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out = BrandingDTO{Organisation: b.Organisation, Primaerfarbe: b.Primaerfarbe, Fusszeile: b.Fusszeile, Einstufung: b.Einstufung}
		if len(b.Logo) > 0 {
			uri := "data:" + b.LogoMime.String + ";base64," + base64.StdEncoding.EncodeToString(b.Logo)
			out.Logo = &uri
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

const maxLogo = 512 << 10

// decodeLogo accepts a base64 PNG/JPEG (optionally as data URI) and checks
// the real format by magic bytes and image header, not by the claimed type.
func decodeLogo(s string) ([]byte, string, error) {
	if i := strings.Index(s, ";base64,"); strings.HasPrefix(s, "data:") && i > 0 {
		s = s[i+len(";base64,"):]
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, "", errors.New("logo must be base64 encoded")
	}
	if len(raw) > maxLogo {
		return nil, "", errors.New("logo must be at most 512 KB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, "", errors.New("logo must be a PNG or JPEG image")
	}
	if cfg.Width > 4000 || cfg.Height > 4000 || cfg.Width < 16 || cfg.Height < 16 {
		return nil, "", errors.New("logo dimensions must be between 16 and 4000 pixels")
	}
	return raw, "image/" + format, nil
}

func (s *Server) putBranding(w http.ResponseWriter, r *http.Request) {
	var in BrandingDTO
	// Logos are larger than ordinary bodies.
	r.Body = http.MaxBytesReader(w, r.Body, maxLogo*2)
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Organisation, in.Fusszeile, in.Einstufung = strings.TrimSpace(in.Organisation), strings.TrimSpace(in.Fusszeile), strings.TrimSpace(in.Einstufung)
	switch {
	case !hexFarbe.MatchString(in.Primaerfarbe):
		writeProblem(w, http.StatusUnprocessableEntity, "primaerfarbe must be #RRGGBB")
		return
	case utf8.RuneCountInString(in.Organisation) > 200 || utf8.RuneCountInString(in.Fusszeile) > 300 || utf8.RuneCountInString(in.Einstufung) > 60:
		writeProblem(w, http.StatusUnprocessableEntity, "text too long")
		return
	}
	var logo []byte
	mime := pgtype.Text{}
	if in.Logo != nil && *in.Logo != "" {
		raw, m, err := decodeLogo(*in.Logo)
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		logo, mime = raw, pgtype.Text{String: m, Valid: true}
	}
	sc := scope(r)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		_, err := q.UpsertBranding(r.Context(), db.UpsertBrandingParams{
			TenantID: sc.TenantID, Organisation: in.Organisation, Primaerfarbe: strings.ToUpper(in.Primaerfarbe),
			Fusszeile: in.Fusszeile, Einstufung: in.Einstufung, Logo: logo, LogoMime: mime, CreatedBy: principal(r).Username,
		})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.getBranding(w, r)
}
