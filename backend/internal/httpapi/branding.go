package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg" // logo formats
	_ "image/png"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// BrandingDTO is a report branding (several per tenant, one default).
type BrandingDTO struct {
	ID           *uuid.UUID `json:"id,omitempty"`
	Name         string     `json:"name"`
	Standard     bool       `json:"standard"`
	Organisation string     `json:"organisation"`
	Primaerfarbe string     `json:"primaerfarbe"`
	Fusszeile    string     `json:"fusszeile"`
	Einstufung   string     `json:"einstufung"`
	Logo         *string    `json:"logo"` // data URI; null = none
	Version      int32      `json:"version"`
}

var hexFarbe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func brandingDTO(b db.Branding, logo []byte, mime string) BrandingDTO {
	id := b.ID
	out := BrandingDTO{ID: &id, Name: b.Name, Standard: b.Standard, Organisation: b.Organisation, Primaerfarbe: b.Primaerfarbe,
		Fusszeile: b.Fusszeile, Einstufung: b.Einstufung, Version: b.Version}
	if len(logo) > 0 {
		uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(logo)
		out.Logo = &uri
	}
	return out
}

func ladeLogo(r *http.Request, q db.Querier, tenant string, id uuid.UUID) ([]byte, string, error) {
	l, err := q.GetBrandingLogo(r.Context(), db.GetBrandingLogoParams{TenantID: tenant, BrandingID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	return l.Logo, l.LogoMime, err
}

// reportBranding returns the branding of a Verbund (or the default).
func reportBranding(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) (report.Branding, error) {
	out := report.Branding{Primaerfarbe: "#1F4E5F", Einstufung: "Intern"}
	b, err := q.VerbundBranding(r.Context(), db.VerbundBrandingParams{TenantID: tenant, VerbundID: vid})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	logo, mime, err := ladeLogo(r, q, tenant, b.ID)
	return report.Branding{Organisation: b.Organisation, Primaerfarbe: b.Primaerfarbe, Fusszeile: b.Fusszeile,
		Einstufung: b.Einstufung, Logo: logo, LogoMime: mime}, err
}

func (s *Server) listBrandings(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := []BrandingDTO{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		bs, err := q.ListBrandings(r.Context(), sc.TenantID)
		if err != nil {
			return err
		}
		for _, b := range bs {
			logo, mime, err := ladeLogo(r, q, sc.TenantID, b.ID)
			if err != nil {
				return err
			}
			out = append(out, brandingDTO(b, logo, mime))
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// getBranding (legacy GET /branding) returns the default branding.
func (s *Server) getBranding(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := BrandingDTO{Name: "Standard", Standard: true, Primaerfarbe: "#1F4E5F", Einstufung: "Intern"}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		b, err := q.GetStandardBranding(r.Context(), sc.TenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		logo, mime, err := ladeLogo(r, q, sc.TenantID, b.ID)
		out = brandingDTO(b, logo, mime)
		return err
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

// brandingEingabe validates a branding from the request body.
func brandingEingabe(w http.ResponseWriter, r *http.Request) (BrandingDTO, []byte, string, bool) {
	var in BrandingDTO
	r.Body = http.MaxBytesReader(w, r.Body, maxLogo*2) // logos are larger than ordinary bodies
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return in, nil, "", false
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Organisation, in.Fusszeile, in.Einstufung = strings.TrimSpace(in.Organisation), strings.TrimSpace(in.Fusszeile), strings.TrimSpace(in.Einstufung)
	if in.Name == "" {
		in.Name = "Standard"
	}
	switch {
	case !hexFarbe.MatchString(in.Primaerfarbe):
		writeProblem(w, http.StatusUnprocessableEntity, "primaerfarbe must be #RRGGBB")
		return in, nil, "", false
	case utf8.RuneCountInString(in.Name) > 120 || utf8.RuneCountInString(in.Organisation) > 200 ||
		utf8.RuneCountInString(in.Fusszeile) > 300 || utf8.RuneCountInString(in.Einstufung) > 60:
		writeProblem(w, http.StatusUnprocessableEntity, "text too long")
		return in, nil, "", false
	}
	if in.Logo != nil && *in.Logo != "" {
		raw, m, err := decodeLogo(*in.Logo)
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, err.Error())
			return in, nil, "", false
		}
		return in, raw, m, true
	}
	return in, nil, "", true
}

func logoSumme(logo []byte) string {
	if len(logo) == 0 {
		return ""
	}
	h := sha256.Sum256(logo)
	return hex.EncodeToString(h[:])
}

// speichereBranding creates (id == nil) or updates a branding.
func (s *Server) speichereBranding(w http.ResponseWriter, r *http.Request, id *uuid.UUID, in BrandingDTO, logo []byte, mime string, legacy bool) {
	sc := scope(r)
	var saved db.Branding
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		if id == nil {
			saved, err = q.CreateBranding(r.Context(), db.CreateBrandingParams{TenantID: sc.TenantID, Name: in.Name, Organisation: in.Organisation,
				Primaerfarbe: strings.ToUpper(in.Primaerfarbe), Fusszeile: in.Fusszeile, Einstufung: in.Einstufung,
				LogoSha256: logoSumme(logo), CreatedBy: principal(r).Username})
		} else {
			saved, err = q.UpdateBranding(r.Context(), db.UpdateBrandingParams{Name: in.Name, Organisation: in.Organisation,
				Primaerfarbe: strings.ToUpper(in.Primaerfarbe), Fusszeile: in.Fusszeile, Einstufung: in.Einstufung,
				LogoSha256: logoSumme(logo), TenantID: sc.TenantID, ID: *id, Version: in.Version})
			if errors.Is(err, pgx.ErrNoRows) {
				return errVersionConflict
			}
		}
		if err != nil {
			return err
		}
		if len(logo) > 0 {
			return q.SetBrandingLogo(r.Context(), db.SetBrandingLogoParams{BrandingID: saved.ID, TenantID: sc.TenantID, Logo: logo, LogoMime: mime})
		}
		return q.DeleteBrandingLogo(r.Context(), db.DeleteBrandingLogoParams{TenantID: sc.TenantID, BrandingID: saved.ID})
	})
	switch {
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "branding was modified by someone else; reload and retry")
	case pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, "Ein Branding mit diesem Namen gibt es schon")
	case err != nil:
		s.internalError(w, r, err)
	default:
		code := http.StatusOK
		if id == nil && !legacy { // the legacy endpoint always answered 200
			code = http.StatusCreated
		}
		writeJSON(w, code, brandingDTO(saved, logo, mime))
	}
}

func (s *Server) createBranding(w http.ResponseWriter, r *http.Request) {
	if in, logo, mime, ok := brandingEingabe(w, r); ok {
		s.speichereBranding(w, r, nil, in, logo, mime, false)
	}
}

func (s *Server) updateBranding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if in, logo, mime, ok := brandingEingabe(w, r); ok {
		s.speichereBranding(w, r, &id, in, logo, mime, false)
	}
}

// putBranding (legacy PUT /branding) updates or creates the default branding.
func (s *Server) putBranding(w http.ResponseWriter, r *http.Request) {
	in, logo, mime, ok := brandingEingabe(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var std *db.Branding
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		b, err := q.GetStandardBranding(r.Context(), sc.TenantID)
		if err == nil {
			std = &b
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if std == nil {
		s.speichereBranding(w, r, nil, in, logo, mime, true)
		return
	}
	in.Name, in.Version = std.Name, std.Version
	s.speichereBranding(w, r, &std.ID, in, logo, mime, true)
}

func (s *Server) deleteBranding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteBranding(r.Context(), db.DeleteBrandingParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	switch {
	case err != nil:
		s.internalError(w, r, err)
	case n == 0:
		writeProblem(w, http.StatusUnprocessableEntity, "Branding nicht gefunden oder Standard (erst ein anderes Branding zum Standard machen)")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) setStandardBranding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		if _, err := q.GetBrandingByID(r.Context(), db.GetBrandingByIDParams{TenantID: sc.TenantID, ID: id}); err != nil {
			return err
		}
		if err := q.StandardBrandingAus(r.Context(), sc.TenantID); err != nil {
			return err
		}
		n, err = q.StandardBrandingSetzen(r.Context(), db.StandardBrandingSetzenParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err == nil && n == 0):
		writeProblem(w, http.StatusNotFound, "branding not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// putVerbundBranding handles PUT /verbuende/{id}/branding {brandingId|null}.
func (s *Server) putVerbundBranding(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		BrandingID *uuid.UUID `json:"brandingId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := scope(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		if in.BrandingID != nil {
			if _, err := q.GetBrandingByID(r.Context(), db.GetBrandingByIDParams{TenantID: sc.TenantID, ID: *in.BrandingID}); err != nil {
				return err
			}
		}
		n, err = q.SetVerbundBranding(r.Context(), db.SetVerbundBrandingParams{BrandingID: optUUID(in.BrandingID), TenantID: sc.TenantID, ID: vid})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err == nil && n == 0):
		writeProblem(w, http.StatusNotFound, "informationsverbund or branding not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
