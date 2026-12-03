// Package tests builds the application for its tests.
package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

// New builds the application with fast, in-memory settings. Options passed
// by a test apply after the defaults.
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":           "testing",
			"APP_DEBUG":         "true",
			"CACHE_STORE":       "memory",
			"OTEL_SDK_DISABLED": "true",
			"QUEUE_CONNECTION":  "sync",
			"SESSION_DRIVER":    "memory",
		}),
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
