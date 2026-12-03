package commands

import (
	"context"

	"go.laravel.com/db"
)

func open(ctx context.Context) {
	_, _ = db.Open(db.Config{}, nil)
}
