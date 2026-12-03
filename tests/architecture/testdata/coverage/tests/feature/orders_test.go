package feature_test

import (
	"testing"

	tt "app/tenancy/tenancytest"
)

const linesTable = "shop_order_lines"

func TestOrdersAreIsolated(t *testing.T) {
	tt.AssertIsolated(t, nil, tt.Resource{Table: "shop_orders", Also: []string{"shop_order_lines"}})
	users := tt.Resource{Table: "users"}
	tt.AssertIsolated(t, nil, users)
	tt.AssertIsolated(t, nil, tt.Resource{Table: linesTable})
}
