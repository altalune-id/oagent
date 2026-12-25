//go:build integration

package widget_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/widget"
)

func TestPostgres_OfTwoWritesFromOneReadOnlyOneLands(t *testing.T) {
	f := newPgFixture(t)
	ref := f.seedAgent(t)
	ctx := in(ref.OrgID)
	svc := widget.NewService(f.store, db.NewTransactor(f.pool), unexpected())
	opened, err := svc.Create(ctx, ref, widget.Settings{Name: "Help"})
	require.NoError(t, err)

	for range 5 {
		var wg sync.WaitGroup
		errs := make([]error, 4)
		for i := range errs {
			wg.Go(func() {
				_, errs[i] = svc.UpdateSeen(ctx, opened.ID, widget.Settings{Name: "Renamed"}, opened.UpdatedAt)
			})
		}
		wg.Wait()

		won := 0
		for _, err := range errs {
			if err == nil {
				won++
				continue
			}
			assert.True(t, widget.IsStaleError(err), "%v", err)
		}
		require.Equal(t, 1, won)
		opened, err = f.store.ByID(ctx, opened.ID)
		require.NoError(t, err)
	}
}
