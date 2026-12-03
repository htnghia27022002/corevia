// Package fixture holds the tenant-owned test resource that F-001's isolation tests use.
// It is test-only: tenancytest applies its migration to the tenant test databases, never to a
// production tenant set. It must not import tenancytest.
package fixture

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Probe is a row of the test-only tenant table isolation_probes.
type Probe struct {
	ID        int64     `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	ParentID  *int64    `json:"parent_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Probe) TableName() string { return "isolation_probes" }

// Table is the fixture's tenant table, which the coverage gate excludes.
const Table = "isolation_probes"

// Migrations are applied to every tenant test database after the tenant set.
var Migrations = []db.Migration{
	{Name: "2026_12_04_900000_create_isolation_probes_table", Run: createIsolationProbesTable},
}

func createIsolationProbesTable(ctx context.Context) error {
	return schema.Create(ctx, Table, func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Length(63).Unique()
		table.String("name")
		table.ForeignID("parent_id").Nullable().References(Table).NullOnDelete()
		table.Timestamps()
	})
}

var probes atomic.Int64

// CreateProbe stores a probe with a unique slug in ctx's tenant, for tenancytest.Resource.
func CreateProbe(ctx context.Context) (int64, error) {
	n := probes.Add(1)
	probe := Probe{Slug: fmt.Sprintf("probe-%d", n), Name: fmt.Sprintf("probe %d", n)}
	err := model.Create(ctx, &probe)

	return probe.ID, err
}
