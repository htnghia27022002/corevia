package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/database/migrations/tenant"
	"app/services"
	"app/tenancy/pools"
	"app/tests"
)

func TestTheTenantPoolRegistryIsBuiltWithDefaults(t *testing.T) {
	client := tests.New(t)

	registry, ok := services.From(client.Context()).TenantPools.(*pools.Registry)
	if !ok {
		t.Fatalf("TenantPools = %T, want *pools.Registry", services.From(client.Context()).TenantPools)
	}
	cfg := registry.Config()
	if cfg.Required != tenant.Required || cfg.Env != "testing" || cfg.LocalURL == "" {
		t.Errorf("Required %q, Env %q, LocalURL set %v", cfg.Required, cfg.Env, cfg.LocalURL != "")
	}
	if cfg.MaxConnections != 3 || cfg.MaxPools != 100 || cfg.PoolIdle != 5*time.Minute || cfg.RegistryTTL != 30*time.Second {
		t.Errorf("defaults = %d connections, %d pools, idle %s, TTL %s", cfg.MaxConnections, cfg.MaxPools, cfg.PoolIdle, cfg.RegistryTTL)
	}
	if cfg.IdleTimeout != time.Minute || cfg.MaxLifetime != 30*time.Minute {
		t.Errorf("connection idle %s, lifetime %s", cfg.IdleTimeout, cfg.MaxLifetime)
	}
}

func TestTheTenantPoolRegistryReadsTheEnvironment(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"TENANT_DB_MAX_CONNECTIONS": "1",
		"TENANT_POOLS_MAX":          "7",
		"TENANT_POOL_IDLE":          "90s",
		"TENANT_REGISTRY_TTL":       "5s",
		"TENANT_DB_SECRET_V1":       "first-key",
		"TENANT_DB_SECRET_V2":       "second-key",
		"TENANT_DB_SECRET_V4":       "after-a-gap",
	}))

	cfg := services.From(client.Context()).TenantPools.(*pools.Registry).Config()
	if cfg.MaxConnections != 1 || cfg.MaxPools != 7 || cfg.PoolIdle != 90*time.Second || cfg.RegistryTTL != 5*time.Second {
		t.Errorf("settings = %d connections, %d pools, idle %s, TTL %s", cfg.MaxConnections, cfg.MaxPools, cfg.PoolIdle, cfg.RegistryTTL)
	}
	if len(cfg.Secrets) != 2 || string(cfg.Secrets[1]) != "first-key" || string(cfg.Secrets[2]) != "second-key" {
		t.Errorf("secrets read = %d versions, want v1 and v2 (reading stops at the first missing version)", len(cfg.Secrets))
	}
}
