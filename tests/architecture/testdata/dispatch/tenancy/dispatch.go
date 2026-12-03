package tenancy

import (
	"context"

	"go.laravel.com/queue"
)

func Dispatch(ctx context.Context, job any) {
	queue.Dispatch(ctx, job)
}
