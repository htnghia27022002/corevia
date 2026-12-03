package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
)

// User maps both users tables: central operators and staff, and a tenant's end users (D-6).
// Both tables keep identical columns, so a column for one kind is nullable in both.
type User struct {
	ID              int64      `json:"id"`
	Kind            UserKind   `json:"kind" db:",default"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	DeactivatedAt   *time.Time `json:"deactivated_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type UserKind string

const (
	Operator UserKind = "operator"
	Staff    UserKind = "staff"
	EndUser  UserKind = "end_user"
)

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
