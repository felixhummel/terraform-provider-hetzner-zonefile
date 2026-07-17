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

func (r *Resource) Create(_ context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	resp.Diagnostics.AddError("Not implemented", "Create is implemented in a later task.")
}

func (r *Resource) Read(_ context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	resp.Diagnostics.AddError("Not implemented", "Read is implemented in a later task.")
}

func (r *Resource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Not implemented", "Update is implemented in a later task.")
}

func (r *Resource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddError("Not implemented", "Delete is implemented in a later task.")
}

func (r *Resource) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.AddError("Not implemented", "ImportState is implemented in a later task.")
}
