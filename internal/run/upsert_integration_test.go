//go:build integration

package run_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/run"
)

// NOTE: past five runs on a connection Postgres may plan the insert generically, where a bound kind no longer picks the partial index.
func TestStore_UpsertThreadKeepsWorkingOnAReusedStatement(t *testing.T) {
	f := newPgFixture(t)
	s := f.seed(t)
	widget := f.widget(t, s)
	for _, scope := range []run.ThreadScope{{Kind: run.ThreadKindAPI}, {Kind: run.ThreadKindTry}, visitorScope(widget, run.VisitorSigned)} {
		t.Run(scope.Kind, func(t *testing.T) {
			actor := f.endUser(t, s)
			for range 20 {
				_, err := f.store.UpsertThread(in(s.org), scope, s.project, s.agent, uuid.NewString(), actor)
				require.NoError(t, err)
			}
		})
	}
}
