package migrations

import "context"

// A migration func that no list registers.
func createStray(ctx context.Context) error { return nil }
