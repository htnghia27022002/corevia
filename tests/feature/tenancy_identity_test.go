package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// AC-17.8
func TestADuplicateStaffEmailIsRefused(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	client.Create(factories.StaffUser, func(user *models.User) { user.Email = "minh@example.com" })

	_, err := factories.StaffUser.Create(ctx, func(user *models.User) { user.Email = "minh@example.com" })
	if !db.IsUniqueViolation(err) {
		t.Fatalf("second staff identity with the same email: err = %v, want a unique violation", err)
	}

	operator := client.Create(factories.StaffUser, func(user *models.User) {
		user.Email = "minh@example.com"
		user.Kind = models.Operator
	})
	if operator.Kind != models.Operator {
		t.Errorf("operator kind = %q, want %q", operator.Kind, models.Operator)
	}
	client.AssertDatabaseCount("users", 2)
}

func TestCentralUsersAreStaffByDefaultAndNeverEndUsers(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	staff := client.Create(factories.User)
	if staff.Kind != models.Staff {
		t.Errorf("default kind = %q, want %q", staff.Kind, models.Staff)
	}

	_, err := factories.User.Create(ctx, func(user *models.User) { user.Kind = models.EndUser })
	if err == nil {
		t.Error("an end user was stored in the central users table")
	}
}
