// Package provider implements the hetznerzone Terraform provider.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonefile"
)

// TypeName is the provider type name and the prefix of all resource names.
const TypeName = "hetznerzone"

type ZoneProvider struct {
	version string
}

var _ provider.Provider = (*ZoneProvider)(nil)

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ZoneProvider{version: version}
	}
}

func (p *ZoneProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = TypeName
	resp.Version = p.version
}

func (p *ZoneProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage Hetzner DNS zones as single BIND zonefiles.",
		Attributes: map[string]schema.Attribute{
			"token": schema.StringAttribute{
				MarkdownDescription: "Hetzner Cloud API token. Falls back to the `HCLOUD_TOKEN` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Hetzner Cloud API endpoint. Overrides the default `https://api.hetzner.cloud/v1`.",
				Optional:            true,
			},
		},
	}
}

type providerModel struct {
	Token    types.String `tfsdk:"token"`
	Endpoint types.String `tfsdk:"endpoint"`
}

func (p *ZoneProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	token := data.Token.ValueString()
	if token == "" {
		token = os.Getenv("HCLOUD_TOKEN")
	}
	if token == "" {
		resp.Diagnostics.AddError(
			"Missing API token",
			"Set the provider `token` attribute or the HCLOUD_TOKEN environment variable.",
		)
		return
	}

	opts := []hcloud.ClientOption{
		hcloud.WithToken(token),
		hcloud.WithApplication("terraform-provider-hetznerzone", p.version),
	}
	if endpoint := data.Endpoint.ValueString(); endpoint != "" {
		opts = append(opts, hcloud.WithEndpoint(endpoint))
	}

	client := hcloud.NewClient(opts...)
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *ZoneProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		zonefile.NewResource,
	}
}

func (p *ZoneProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}
