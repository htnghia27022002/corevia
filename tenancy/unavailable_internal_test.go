package tenancy

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

// DV-3: background work can outlive its lease, so a query on a pool the registry has closed
// counts as an unavailable tenant database, not as a server error.
func TestAQueryOnAClosedPoolCountsAsUnavailable(t *testing.T) {
	pool, err := db.Open(db.Config{URL: "postgres://user:secret@127.0.0.1:1/closed"}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	_, err = db.SelectOne[int](pool.Context(context.Background()), "select 1")

	if !isUnavailable(err) {
		t.Errorf("isUnavailable(%v) = false, want true", err)
	}
	for _, sentinel := range []error{ErrUnavailable, ErrNoTenantDatabase, ErrSchemaBehind} {
		if !isUnavailable(fmt.Errorf("wrapped: %w", sentinel)) {
			t.Errorf("isUnavailable(%v) = false, want true", sentinel)
		}
	}
	for _, other := range []error{nil, errors.New("boom"), ErrUnknownTenant, ErrNoTenant} {
		if isUnavailable(other) {
			t.Errorf("isUnavailable(%v) = true, want false", other)
		}
	}
}
