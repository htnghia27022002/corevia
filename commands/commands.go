package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Inspire{},
	&TenantsMigrate{},
	&TenantsMigrateStatus{},
	&TenantsDemo{},
	&TenantsCreate{},
}
