// Command grc is the grc-tool server binary.
//
//	grc serve    run the HTTP API (applies migrations first)
//	grc migrate  apply database migrations and exit
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/grc-tool/grc-tool/backend/internal/auth"
	"github.com/grc-tool/grc-tool/backend/internal/config"
	"github.com/grc-tool/grc-tool/backend/internal/httpapi"
	"github.com/grc-tool/grc-tool/backend/internal/importer/vna"
	"github.com/grc-tool/grc-tool/backend/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "serve":
		err = serve(ctx, log)
	case "migrate":
		err = migrate(ctx, log)
	case "vna-inspect":
		err = vnaInspect(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q (want serve|migrate|vna-inspect)", cmd)
	}
	if err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// vnaInspect prints a structural summary of a verinice archive (no content values).
func vnaInspect(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: grc vna-inspect <file.vna>")
	}
	a, closer, err := vna.Open(args[0], vna.DefaultLimits)
	if err != nil {
		return err
	}
	defer closer.Close()
	a.Stats().Print(os.Stdout)
	decoded, failures := a.DecodeCheck()
	fmt.Printf("\nDecode check: %d coded values decoded, %d attribute(s) with failures\n", decoded, len(failures))
	for name, n := range failures {
		fmt.Printf("  %6d  %s\n", n, name)
	}
	return nil
}

func migrate(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := store.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	log.Info("migrations applied")
	return nil
}

func serve(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := store.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	verifier := auth.NewOIDCVerifier(ctx, cfg.OIDCIssuer, cfg.OIDCJWKSURL, cfg.OIDCAudience, cfg.TenantGroupPrefix)
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           httpapi.New(st, st, verifier, log).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
