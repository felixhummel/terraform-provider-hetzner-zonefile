package zonefile

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonetext"
)

type model struct {
	ID                       types.Int64            `tfsdk:"id"`
	Name                     types.String           `tfsdk:"name"`
	Content                  zonetext.ZonefileValue `tfsdk:"content"`
	Labels                   types.Map              `tfsdk:"labels"`
	DeleteProtection         types.Bool             `tfsdk:"delete_protection"`
	AuthoritativeNameservers types.List             `tfsdk:"authoritative_nameservers"`
}

// applyZone copies API zone fields into the model. Content is deliberately
// not touched here: it needs semantic comparison, which the callers own.
func (m *model) applyZone(ctx context.Context, zone *hcloud.Zone) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ID = types.Int64Value(zone.ID)
	m.Name = types.StringValue(zone.Name)
	m.DeleteProtection = types.BoolValue(zone.Protection.Delete)

	// Keep null when the API has no labels and the prior value was null, so
	// an unset attribute does not flip between null and {}.
	if len(zone.Labels) == 0 && m.Labels.IsNull() {
		m.Labels = types.MapNull(types.StringType)
	} else {
		labels, d := types.MapValueFrom(ctx, types.StringType, zone.Labels)
		diags.Append(d...)
		m.Labels = labels
	}

	ns, d := types.ListValueFrom(ctx, types.StringType, zone.AuthoritativeNameservers.Assigned)
	diags.Append(d...)
	m.AuthoritativeNameservers = ns

	return diags
}

// labelMap converts the labels attribute for API calls. Null or unknown
// becomes an empty, non-nil map (the API treats that as "no labels").
func (m *model) labelMap(ctx context.Context) (map[string]string, diag.Diagnostics) {
	labels := map[string]string{}
	if m.Labels.IsNull() || m.Labels.IsUnknown() {
		return labels, nil
	}
	diags := m.Labels.ElementsAs(ctx, &labels, false)
	return labels, diags
}
