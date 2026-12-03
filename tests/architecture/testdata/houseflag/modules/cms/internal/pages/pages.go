package pages

import "app/models"

func Branding(tenant models.Tenant) string {
	if tenant.IsHouse {
		return "house"
	}
	return "tenant"
}
