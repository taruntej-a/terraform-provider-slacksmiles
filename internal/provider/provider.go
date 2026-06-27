package provider

import (
	"context"
	"net/http"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/tarunteja/terraform-provider-slacksmiles/internal/client"
)

var _ provider.Provider = (*slacksmilesProvider)(nil)

type providerData struct {
	Slack *client.Slack
	HTTP  *http.Client
}

type slacksmilesProvider struct {
	version string
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &slacksmilesProvider{version: version}
	}
}

func (p *slacksmilesProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "slacksmiles"
	resp.Version = p.version
}

func (p *slacksmilesProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Schedule daily jokes and memes into a Slack channel using a Slack bot token.",
		Attributes: map[string]schema.Attribute{
			"slack_token": schema.StringAttribute{
				MarkdownDescription: "Slack bot token (`xoxb-...`). Can also be set with the `SLACK_TOKEN` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
		},
	}
}

type providerModel struct {
	SlackToken types.String `tfsdk:"slack_token"`
}

func (p *slacksmilesProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if cfg.SlackToken.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("slack_token"),
			"Unknown Slack token",
			"The slack_token value is not known at plan time. Set it to a static value or via the SLACK_TOKEN environment variable.",
		)
		return
	}

	token := os.Getenv("SLACK_TOKEN")
	if !cfg.SlackToken.IsNull() {
		token = cfg.SlackToken.ValueString()
	}

	if token == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("slack_token"),
			"Missing Slack token",
			"Set slack_token in the provider block or the SLACK_TOKEN environment variable to a Slack bot token (xoxb-...).",
		)
		return
	}

	data := &providerData{
		Slack: client.NewSlack(token),
		HTTP:  client.DefaultHTTPClient(),
	}
	resp.DataSourceData = data
	resp.ResourceData = data
}

func (p *slacksmilesProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewDailyScheduleResource,
	}
}

func (p *slacksmilesProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewChannelDataSource,
	}
}
