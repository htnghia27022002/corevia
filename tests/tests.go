package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

// Environment is every test's configuration: in-memory and fake drivers.
var Environment = laraveltest.Env(map[string]string{
	"APP_ENV":              "testing",
	"APP_DEBUG":            "true",
	"BCRYPT_ROUNDS":        "4",
	"BROADCAST_CONNECTION": "discard",
	"CACHE_STORE":          "memory",
	"FEATURE_STORE":        "memory",
	"INERTIA_SSR":          "false",
	"MAIL_MAILER":          "log",
	"OTEL_SDK_DISABLED":    "true",
	"PLATFORM_DOMAIN":      "example.com",
	"QUEUE_CONNECTION":     "sync",
	"SEARCH_ENGINE":        "database",
	"SESSION_DRIVER":       "memory",
	"SMS_SENDER":           "log",
	"WORKFLOW_STORE":       "memory",
})

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{Environment, laraveltest.RefreshDatabase}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
