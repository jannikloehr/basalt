// Package httpapi implements the REST API described in api/openapi.yaml.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/grc-tool/grc-tool/backend/internal/auth"
	"github.com/grc-tool/grc-tool/backend/internal/store"
	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

// TxRunner runs fn in a tenant- and actor-scoped transaction (implemented by store.Store).
type TxRunner interface {
	InTenant(ctx context.Context, sc store.Scope, fn func(q db.Querier) error) error
}

// scope derives the transaction scope from the authenticated request.
func scope(r *http.Request) store.Scope {
	p, _ := auth.FromContext(r.Context())
	name := p.Name
	if name == "" {
		name = p.Username
	}
	return store.Scope{
		TenantID:  p.TenantID,
		ActorSub:  p.Subject,
		ActorName: name,
		RequestID: middleware.GetReqID(r.Context()),
	}
}

type Pinger interface {
	Ping(ctx context.Context) error
}

type Server struct {
	tx       TxRunner
	db       Pinger
	verifier auth.Verifier
	log      *slog.Logger
}

func New(tx TxRunner, pinger Pinger, v auth.Verifier, log *slog.Logger) *Server {
	return &Server{tx: tx, db: pinger, verifier: v, log: log}
}

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, s.logRequests, middleware.Recoverer)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", s.ready)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.Middleware(s.verifier, writeProblem))
		r.Get("/me", s.me)
		r.Route("/verbuende", func(r chi.Router) {
			r.With(requireRole(auth.ReadRoles...)).Get("/", s.listVerbuende)
			r.With(requireRole(auth.WriteRoles...)).Post("/", s.createVerbund)
			r.With(requireRole(auth.ReadRoles...)).Get("/{id}", s.getVerbund)
			r.With(requireRole(auth.WriteRoles...)).Put("/{id}", s.updateVerbund)
			r.With(requireRole(auth.DeleteRoles...)).Delete("/{id}", s.deleteVerbund)
			r.With(requireRole(auth.ReadRoles...)).Get("/{id}/history", s.verbundHistory)
			r.With(requireRole(auth.WriteRoles...)).Post("/{id}/restore", s.restoreVerbund)
			r.With(requireRole(auth.ReadRoles...)).Get("/{id}/uebersicht", s.verbundUebersicht)
			r.With(requireRole(auth.ReadRoles...)).Get("/{id}/zielobjekte", s.listZielobjekte)
			r.With(requireRole(auth.WriteRoles...)).Post("/{id}/zielobjekte", s.createZielobjekt)
			r.With(requireRole(auth.ReadRoles...)).Get("/{id}/beziehungen", s.listBeziehungen)
			r.With(requireRole(auth.WriteRoles...)).Post("/{id}/beziehungen", s.createBeziehung)
		})
		r.Route("/zielobjekte/{id}", func(r chi.Router) {
			r.With(requireRole(auth.ReadRoles...)).Get("/", s.getZielobjekt)
			r.With(requireRole(auth.WriteRoles...)).Put("/", s.updateZielobjekt)
			r.With(requireRole(auth.WriteRoles...)).Delete("/", s.deleteZielobjekt)
			r.With(requireRole(auth.ReadRoles...)).Get("/history", s.entityHistory(entityZielobjekt))
			r.With(requireRole(auth.WriteRoles...)).Post("/restore", s.restoreZielobjekt)
		})
		r.Route("/beziehungen/{id}", func(r chi.Router) {
			r.With(requireRole(auth.WriteRoles...)).Delete("/", s.deleteBeziehung)
			r.With(requireRole(auth.ReadRoles...)).Get("/history", s.entityHistory(entityBeziehung))
			r.With(requireRole(auth.WriteRoles...)).Post("/restore", s.restoreBeziehung)
		})
		r.With(requireRole(auth.ReadRoles...)).Get("/objekttypen", s.objekttypen)
		r.Route("/audit", func(r chi.Router) {
			r.Use(requireRole(auth.AuditRoles...))
			r.Get("/", s.listAudit)
			r.Get("/verify", s.verifyAudit)
		})
	})
	return r
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	writeJSON(w, http.StatusOK, p)
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}

func requireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.FromContext(r.Context())
			if !ok || !p.HasAnyRole(roles...) {
				writeProblem(w, http.StatusForbidden, "insufficient role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		s.log.Info("http",
			"method", r.Method, "path", r.URL.Path, "status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", middleware.GetReqID(r.Context()))
	})
}

func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("internal error", "err", err, "request_id", middleware.GetReqID(r.Context()))
	writeProblem(w, http.StatusInternalServerError, "internal error")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeProblem writes an RFC 9457 problem details response.
func writeProblem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "about:blank",
		"title":  http.StatusText(status),
		"status": status,
		"detail": detail,
	})
}

// decodeJSON decodes a size-limited JSON body and rejects unknown fields.
func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.New("invalid JSON body: " + err.Error())
	}
	return nil
}
