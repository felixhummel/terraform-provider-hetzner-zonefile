// Package zonefile implements the hetznerzone_file resource: a Hetzner DNS
// zone managed from a single BIND zonefile.
package zonefile

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonetext"
)

// ResourceType is the type name of the hetznerzone_file resource.
const ResourceType = "hetznerzone_file"

type Resource struct {
	client *hcloud.Client
}

var (
	_ resource.Resource                = (*Resource)(nil)
	_ resource.ResourceWithConfigure   = (*Resource)(nil)
	_ resource.ResourceWithModifyPlan  = (*Resource)(nil)
	_ resource.ResourceWithImportState = (*Resource)(nil)
)

func NewResource() resource.Resource {
	return &Resource{}
}

func (r *Resource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = ResourceType
}

func (r *Resource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return // provider not configured yet (e.g. during validate)
	}
	client, ok := req.ProviderData.(*hcloud.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data",
			fmt.Sprintf("Expected *hcloud.Client, got %T. This is a bug in the provider.", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *Resource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `Manages a Hetzner DNS zone from a single BIND zonefile.

The zone name is derived from the ` + "`$ORIGIN`" + ` directive, which is required.
Formatting differences between your file and Hetzner's export never cause diffs;
comparison happens on parsed records. The SOA serial is managed by Hetzner and
always ignored.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				MarkdownDescription: "ID of the zone.",
				Computed:            true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Zone name, derived from `$ORIGIN` (without trailing dot). Changing `$ORIGIN` forces zone replacement.",
				Computed:            true,
			},
			"content": schema.StringAttribute{
				MarkdownDescription: "BIND zonefile describing all records of the zone. Must contain an `$ORIGIN` directive.",
				CustomType:          zonetext.ZonefileType{},
				Required:            true,
				PlanModifiers: []planmodifier.String{
					semanticEquals{},
				},
			},
			"labels": schema.MapAttribute{
				MarkdownDescription: "Hetzner labels for the zone.",
				ElementType:         types.StringType,
				Optional:            true,
			},
			"delete_protection": schema.BoolAttribute{
				MarkdownDescription: "Prevent the zone from being deleted. Must be `false` before `terraform destroy` can succeed.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"authoritative_nameservers": schema.ListAttribute{
				MarkdownDescription: "Hetzner nameservers assigned to the zone, for delegation.",
				ElementType:         types.StringType,
				Computed:            true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// ModifyPlan derives the planned zone name from $ORIGIN and requires
// replacement when it changes.
func (r *Resource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy plan
	}

	var content zonetext.ZonefileValue
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("content"), &content)...)
	if resp.Diagnostics.HasError() || content.IsNull() || content.IsUnknown() {
		return // name stays unknown until content is known
	}

	name, err := zonetext.Origin(content.ValueString())
	if err != nil {
		return // ValidateAttribute reports this with proper context
	}

	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("name"), name)...)

	if req.State.Raw.IsNull() {
		return // create: nothing to replace
	}
	var stateName types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("name"), &stateName)...)
	if !stateName.IsNull() && stateName.ValueString() != name {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("name"))
	}
}

func (r *Resource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	labels, diags := plan.labelMap(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// ModifyPlan derived the name from $ORIGIN; the zonefile is imported as
	// part of zone creation. If a step after Create fails, the zone exists
	// but is not in state — `terraform import <name>` recovers.
	result, _, err := r.client.Zone.Create(ctx, hcloud.ZoneCreateOpts{
		Name:     plan.Name.ValueString(),
		Mode:     hcloud.ZoneModePrimary,
		Labels:   labels,
		Zonefile: plan.Content.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Creating zone", err.Error())
		return
	}

	if result.Action != nil {
		if err := r.client.Action.WaitFor(ctx, result.Action); err != nil {
			resp.Diagnostics.AddError("Waiting for zone creation", err.Error())
			return
		}
	}

	if plan.DeleteProtection.ValueBool() {
		action, _, err := r.client.Zone.ChangeProtection(ctx, result.Zone, hcloud.ZoneChangeProtectionOpts{
			Delete: hcloud.Ptr(true),
		})
		if err != nil {
			resp.Diagnostics.AddError("Enabling delete protection", err.Error())
			return
		}
		if err := r.client.Action.WaitFor(ctx, action); err != nil {
			resp.Diagnostics.AddError("Waiting for delete protection", err.Error())
			return
		}
	}

	zone, _, err := r.client.Zone.GetByID(ctx, result.Zone.ID)
	if err != nil {
		resp.Diagnostics.AddError("Reading back created zone", err.Error())
		return
	}
	if zone == nil {
		resp.Diagnostics.AddError("Reading back created zone", "zone disappeared after creation")
		return
	}

	resp.Diagnostics.Append(plan.applyZone(ctx, zone)...)
	// plan.Content stays exactly as configured: user formatting is the state.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *Resource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	zone, _, err := r.client.Zone.GetByID(ctx, state.ID.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Reading zone", err.Error())
		return
	}
	if zone == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	export, _, err := r.client.Zone.ExportZonefile(ctx, zone)
	if err != nil {
		resp.Diagnostics.AddError("Exporting zonefile", err.Error())
		return
	}

	if state.Content.IsNull() {
		// terraform import: no prior content, adopt the export.
		state.Content = zonetext.NewZonefileValue(export.Zonefile)
	} else {
		equal, err := zonetext.Equal(state.Content.ValueString(), export.Zonefile, zone.Name)
		if err != nil || !equal {
			// Real drift (or content we can no longer parse): adopt the
			// export so the plan shows a diff against the configuration.
			state.Content = zonetext.NewZonefileValue(export.Zonefile)
		}
	}

	resp.Diagnostics.Append(state.applyZone(ctx, zone)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *Resource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	zone := &hcloud.Zone{ID: state.ID.ValueInt64()}

	// Semantic equality already filtered formatting-only changes during
	// planning: a differing planned value means the records really changed.
	if plan.Content.ValueString() != state.Content.ValueString() {
		action, _, err := r.client.Zone.ImportZonefile(ctx, zone, hcloud.ZoneImportZonefileOpts{
			Zonefile: plan.Content.ValueString(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Importing zonefile", err.Error())
			return
		}
		if err := r.client.Action.WaitFor(ctx, action); err != nil {
			resp.Diagnostics.AddError("Waiting for zonefile import", err.Error())
			return
		}
	}

	if !plan.Labels.Equal(state.Labels) {
		labels, diags := plan.labelMap(ctx)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if _, _, err := r.client.Zone.Update(ctx, zone, hcloud.ZoneUpdateOpts{Labels: labels}); err != nil {
			resp.Diagnostics.AddError("Updating zone labels", err.Error())
			return
		}
	}

	if !plan.DeleteProtection.Equal(state.DeleteProtection) {
		action, _, err := r.client.Zone.ChangeProtection(ctx, zone, hcloud.ZoneChangeProtectionOpts{
			Delete: hcloud.Ptr(plan.DeleteProtection.ValueBool()),
		})
		if err != nil {
			resp.Diagnostics.AddError("Changing delete protection", err.Error())
			return
		}
		if err := r.client.Action.WaitFor(ctx, action); err != nil {
			resp.Diagnostics.AddError("Waiting for delete protection change", err.Error())
			return
		}
	}

	full, _, err := r.client.Zone.GetByID(ctx, zone.ID)
	if err != nil {
		resp.Diagnostics.AddError("Reading back updated zone", err.Error())
		return
	}
	if full == nil {
		resp.Diagnostics.AddError("Reading back updated zone", "zone disappeared during update")
		return
	}

	resp.Diagnostics.Append(plan.applyZone(ctx, full)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *Resource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, _, err := r.client.Zone.Delete(ctx, &hcloud.Zone{ID: state.ID.ValueInt64()})
	if err != nil {
		resp.Diagnostics.AddError(
			"Deleting zone",
			"If delete protection is enabled, set delete_protection = false and apply first. API error: "+err.Error(),
		)
		return
	}
	if result.Action != nil {
		if err := r.client.Action.WaitFor(ctx, result.Action); err != nil {
			resp.Diagnostics.AddError("Waiting for zone deletion", err.Error())
			return
		}
	}
}

// ImportState accepts a zone ID or a zone name. It seeds id and name; the
// framework then calls Read, which fills everything else including content.
func (r *Resource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	zone, _, err := r.client.Zone.Get(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Importing zone", err.Error())
		return
	}
	if zone == nil {
		resp.Diagnostics.AddError("Importing zone", fmt.Sprintf("zone %q not found", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), zone.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), zone.Name)...)
}
