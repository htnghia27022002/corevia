package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/date"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestDeactivatedUsersAreNeitherFoundNorLoggedIn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	active := client.Create(factories.StaffUser)
	deactivated := client.Create(factories.StaffUser, func(user *models.User) {
		user.DeactivatedAt = new(date.Now(ctx))
	})

	users := models.Users{}
	for _, tc := range []struct {
		user  models.User
		found bool
	}{{active, true}, {deactivated, false}} {
		byID, err := users.Find(ctx, strconv.FormatInt(tc.user.ID, 10))
		if err != nil {
			t.Fatal(err)
		}
		byEmail, err := users.FindForLogin(ctx, tc.user.Email)
		if err != nil {
			t.Fatal(err)
		}
		if (byID != nil) != tc.found || (byEmail != nil) != tc.found {
			t.Errorf("user %d: found by ID %v, by email %v; want %v", tc.user.ID, byID != nil, byEmail != nil, tc.found)
		}
	}
}
