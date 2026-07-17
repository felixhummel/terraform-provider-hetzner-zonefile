package zonefile

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonetext"
)

// semanticEquals keeps the state's content text in the plan when the
// configured content describes the same DNS record set. The framework applies
// StringSemanticEquals only to Read/Create/Update responses, never during
// planning, so without this modifier a pure reformat of the zonefile would
// plan as an update. The comparison itself stays in zonetext.
type semanticEquals struct{}

var _ planmodifier.String = semanticEquals{}

func (m semanticEquals) Description(ctx context.Context) string {
	return m.MarkdownDescription(ctx)
}

func (m semanticEquals) MarkdownDescription(context.Context) string {
	return "Suppresses diffs when the configured zonefile describes the same record set as the state."
}

func (m semanticEquals) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	equal, err := zonetext.Equal(req.StateValue.ValueString(), req.PlanValue.ValueString(), "")
	if err != nil || !equal {
		return // real change (or unparseable content): keep the text diff
	}
	resp.PlanValue = req.StateValue
}
