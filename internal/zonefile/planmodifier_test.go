package zonefile

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// The exact pair from the acceptance suite's PlanOnly reformat step: same
// records, entirely different text (relative names vs FQDNs, comments,
// implicit TTLs, different SOA serial).
const stateContent = `$ORIGIN tf-acc-106165.de.
$TTL 600
; SOA
@	IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 1 86400 10800 3600000 3600
; NS
@	IN	NS	helium.ns.hetzner.de.
@	IN	NS	hydrogen.ns.hetzner.com.
@	IN	NS	oxygen.ns.hetzner.com.
; records
@	IN	A	127.0.0.1
www	IN	A	127.0.0.2
`

const reformattedContent = `$ORIGIN tf-acc-106165.de.
www.tf-acc-106165.de. 600 IN A 127.0.0.2
tf-acc-106165.de. 600 IN A 127.0.0.1
tf-acc-106165.de. 600 IN NS oxygen.ns.hetzner.com.
tf-acc-106165.de. 600 IN NS hydrogen.ns.hetzner.com.
tf-acc-106165.de. 600 IN NS helium.ns.hetzner.de.
tf-acc-106165.de. 600 IN SOA hydrogen.ns.hetzner.com. dns.hetzner.com. 99 86400 10800 3600000 3600
`

const changedContent = `$ORIGIN tf-acc-106165.de.
$TTL 600
@	IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 1 86400 10800 3600000 3600
@	IN	NS	helium.ns.hetzner.de.
www	IN	A	203.0.113.7
`

func modify(t *testing.T, state, plan basetypes.StringValue) basetypes.StringValue {
	t.Helper()
	req := planmodifier.StringRequest{StateValue: state, PlanValue: plan}
	resp := &planmodifier.StringResponse{PlanValue: plan}
	semanticEquals{}.PlanModifyString(context.Background(), req, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	return resp.PlanValue
}

func TestSemanticEqualsPlanModifier(t *testing.T) {
	t.Run("reformat keeps the state text", func(t *testing.T) {
		got := modify(t, basetypes.NewStringValue(stateContent), basetypes.NewStringValue(reformattedContent))
		if got.ValueString() != stateContent {
			t.Fatal("expected plan value to keep the state content")
		}
	})

	t.Run("real record change keeps the planned text", func(t *testing.T) {
		got := modify(t, basetypes.NewStringValue(stateContent), basetypes.NewStringValue(changedContent))
		if got.ValueString() != changedContent {
			t.Fatal("expected plan value to keep the configured content")
		}
	})

	t.Run("create with null state keeps the planned text", func(t *testing.T) {
		got := modify(t, basetypes.NewStringNull(), basetypes.NewStringValue(stateContent))
		if got.ValueString() != stateContent {
			t.Fatal("expected plan value to stay untouched on create")
		}
	})

	t.Run("unknown plan value stays unknown", func(t *testing.T) {
		got := modify(t, basetypes.NewStringValue(stateContent), basetypes.NewStringUnknown())
		if !got.IsUnknown() {
			t.Fatal("expected plan value to stay unknown")
		}
	})

	t.Run("unparseable state keeps the planned text", func(t *testing.T) {
		got := modify(t, basetypes.NewStringValue("not a zonefile"), basetypes.NewStringValue(stateContent))
		if got.ValueString() != stateContent {
			t.Fatal("expected plan value to keep the configured content")
		}
	})
}
