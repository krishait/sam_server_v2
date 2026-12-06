package goods

import (
	"os"
	"testing"
)

// BILLING_CHARGE_XML=/path/Charge.xml go test ./internal/goods -run Real -v
func TestRealChargeXML(t *testing.T) {
	p := os.Getenv("BILLING_CHARGE_XML")
	if p == "" {
		t.Skip("BILLING_CHARGE_XML not set")
	}
	items, warns, err := Parse(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		t.Logf("%-22s cents=%-6d cash=%-6d type=%d tid=%d idx=%d", it.ID, it.Cents, it.Cash, it.Type, it.ActivityTID(), it.ActivityIdx())
	}
	t.Logf("%d items, warnings %v", len(items), warns)
}
