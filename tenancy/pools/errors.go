package pools

import "net/http"

// The registry gates' errors. Their messages are fixed and neutral: they never name a tenant,
// database, host or credential (Q-13). A cause is kept for logging and never shown.
var (
	ErrUnknownTenant    error = &failure{message: "Not Found", status: http.StatusNotFound}
	ErrNoTenantDatabase error = &failure{message: unavailable, status: http.StatusServiceUnavailable}
	ErrUnavailable      error = &failure{message: unavailable, status: http.StatusServiceUnavailable}
	ErrSchemaBehind     error = &failure{message: unavailable, status: http.StatusServiceUnavailable}
)

const unavailable = "Service temporarily unavailable."

type failure struct {
	sentinel *failure
	message  string
	status   int
	cause    error
}

func (f *failure) Error() string   { return f.message }
func (f *failure) StatusCode() int { return f.status }

func (f *failure) Is(target error) bool {
	t, ok := target.(*failure)

	return ok && f.sentinel == t
}

// because returns sentinel with the cause kept out of its message and out of errors.Unwrap,
// because a driver's connect error names the user and the database...
func because(sentinel error, cause error) error {
	s := sentinel.(*failure)

	return &failure{sentinel: s, message: s.message, status: s.status, cause: cause}
}
