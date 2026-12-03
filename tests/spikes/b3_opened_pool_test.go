package spikes_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

type secretProbe struct {
	ID     int64                   `json:"id"`
	Secret crypt.Encrypted[string] `json:"-"`
}

func (secretProbe) TableName() string { return "spike_secrets" }

func createSecrets(t *testing.T, ctx context.Context) {
	t.Helper()
	err := schema.Create(ctx, "spike_secrets", func(table *schema.Blueprint) {
		table.ID()
		table.Text("secret")
	})
	if err != nil {
		t.Fatal(err)
	}
}

// B3 (T-6): a crypt.Encrypted field on a pool opened with db.Open.
func TestB3OpenedPoolsNeedTheApplicationsEncrypter(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	pool := tenantDatabase(t, ctx, "b3", db.Config{MaxConnections: 2})
	createSecrets(t, pool.Context(ctx))

	bare := pool.Context(ctx)
	errBare := model.Create(bare, &secretProbe{Secret: crypt.Encrypted[string]{Value: "s3cret"}})
	t.Logf("create on a pool without an encrypter: %v", errBare)
	if errBare == nil {
		t.Error("an encrypted field was written without an encrypter")
	}

	encrypter, err := crypt.From(ctx)
	if err != nil {
		t.Fatalf("crypt.From at acquire time: %v", err)
	}
	wrapped := pool.WithEncrypter(encrypter).Context(ctx)
	saved := secretProbe{Secret: crypt.Encrypted[string]{Value: "s3cret"}}
	if err := model.Create(wrapped, &saved); err != nil {
		t.Fatalf("create with the encrypter: %v", err)
	}

	found, err := model.Find[secretProbe](wrapped, saved.ID)
	if err != nil || found.Secret.Value != "s3cret" {
		t.Errorf("round trip = %q, %v", found.Secret.Value, err)
	}
	raw, err := db.SelectOne[string](bare, "select secret from spike_secrets where id = ?", saved.ID)
	if err != nil || strings.Contains(raw, "s3cret") {
		t.Errorf("stored column = %q, %v; want ciphertext", raw, err)
	}
}

// B3 (T-6): Options.QueryListener does not reach opened pools; db.Config.Listener and Logger do.
func TestB3OpenedPoolsGetNoListenerOrLoggerUnlessConfigured(t *testing.T) {
	var mu sync.Mutex
	var appQueries []string
	client := newClient(t, laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
		options.QueryListener = func(ctx context.Context, q db.ExecutedQuery) {
			mu.Lock()
			defer mu.Unlock()
			appQueries = append(appQueries, q.Connection+": "+q.SQL)
		}
	}))
	ctx := client.Context()

	var poolQueries []string
	records := &recordingHandler{}
	pool := tenantDatabase(t, ctx, "b3l", db.Config{
		Name:   "tenant",
		Logger: slog.New(records),
		Listener: func(ctx context.Context, q db.ExecutedQuery) {
			poolQueries = append(poolQueries, q.Connection+": "+q.SQL)
		},
	})
	appQueries, poolQueries, records.lines = nil, nil, nil

	if _, err := db.Exec(pool.Context(ctx), "select 'opened-pool-marker'"); err != nil {
		t.Fatal(err)
	}

	for _, q := range appQueries {
		if strings.Contains(q, "opened-pool-marker") {
			t.Errorf("Options.QueryListener saw an opened pool's query: %s", q)
		}
	}
	if !slices.Contains(poolQueries, "tenant: select 'opened-pool-marker'") {
		t.Errorf("db.Config.Listener saw %v", poolQueries)
	}
	if len(records.lines) == 0 {
		t.Error("db.Config.Logger logged nothing")
	}
	t.Logf("opened pool logger lines: %v", records.lines)
	if slog.Default() == nil {
		t.Error("no default slog logger")
	}
}

type recordingHandler struct {
	mu    sync.Mutex
	lines []string
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h *recordingHandler) WithGroup(string) slog.Handler            { return h }

func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	line := r.Level.String() + " " + r.Message
	r.Attrs(func(a slog.Attr) bool { line += " " + a.String(); return true })
	h.lines = append(h.lines, line)
	return nil
}
