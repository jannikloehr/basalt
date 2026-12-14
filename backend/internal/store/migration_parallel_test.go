package store_test

import (
	"io"
	"log/slog"

	"context"
	"github.com/jannikloehr/basalt/backend/internal/catalog"
	"sync"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
)

// Every API pod migrates in its init container: several replicas start the
// migration at the same moment and must not get in each other's way.
func TestMigrationParallel(t *testing.T) {
	tdb := storetest.NewBis(t, 1)
	var wg sync.WaitGroup
	fehler := make(chan error, 7)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fehler <- store.Migrate(context.Background(), tdb.OwnerURL)
		}()
	}
	wg.Wait()
	// The shipped catalogs as well: several replicas import at once.
	var wg2 sync.WaitGroup
	for range 3 {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			fehler <- catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil)))
		}()
	}
	wg2.Wait()
	close(fehler)
	for err := range fehler {
		if err != nil {
			t.Errorf("parallel migration: %v", err)
		}
	}
}
