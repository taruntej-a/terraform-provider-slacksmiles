package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*channelDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*channelDataSource)(nil)
)

type channelDataSource struct {
	data *providerData
}

// NewChannelDataSource constructs the slacksmiles_channel data source.
func NewChannelDataSource() datasource.DataSource {
	return &channelDataSource{}
}

type channelDataSourceModel struct {
	Name types.String `tfsdk:"name"`
	ID   types.String `tfsdk:"id"`
}

func (d *channelDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_channel"
}

func (d *channelDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an existing Slack channel by name and returns its ID.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "The channel name (without the leading `#`).",
				Required:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "The resolved Slack channel ID.",
				Computed:            true,
			},
		},
	}
}

func (d *channelDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data type",
			fmt.Sprintf("Expected *providerData, got %T.", req.ProviderData),
		)
		return
	}
	d.data = data
}

func (d *channelDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state channelDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := d.data.Slack.LookupChannelID(ctx, state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to look up Slack channel", err.Error())
		return
	}

	state.ID = types.StringValue(id)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
