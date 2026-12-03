package shop

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
)

type Module struct{}

func (*Module) Register(app *laravel.Registrar) error {
	var tables []db.Migration
	app.Migrations(tables...)

	return nil
}
