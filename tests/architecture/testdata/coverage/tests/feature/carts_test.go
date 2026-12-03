package feature_test

import (
	"testing"

	tt "app/tenancy/tenancytest"
)

// A Resource that is never passed to AssertIsolated covers nothing.
var carts = tt.Resource{Table: "shop_carts"}

func TestCarts(t *testing.T) {}
