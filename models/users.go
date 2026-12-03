package models

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// Users finds users in the users table of the database bound to ctx:
// central staff and operators, or a tenant's end users.
type Users struct {
	auth.ModelUsers[User]
}

func (Users) Find(ctx context.Context, id string) (*User, error) {
	user, err := model.Query[User]().WhereNull("deactivated_at").Find(ctx, id)

	return auth.Found(&user, err)
}

func (Users) FindForLogin(ctx context.Context, email string) (*User, error) {
	user, err := model.Query[User]().WhereNull("deactivated_at").Where("email", "=", email).First(ctx)

	return auth.Found(&user, err)
}
