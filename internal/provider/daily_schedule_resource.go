package provider

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/tarunteja/terraform-provider-slacksmiles/internal/client"
)

const (
	maxScheduleDays = 120
	dateLayout      = "2006-01-02"
)

var timeOfDayRegex = regexp.MustCompile(`^([01]?[0-9]|2[0-3]):[0-5][0-9]$`)

var (
	_ resource.Resource                = (*dailyScheduleResource)(nil)
	_ resource.ResourceWithConfigure   = (*dailyScheduleResource)(nil)
	_ resource.ResourceWithImportState = (*dailyScheduleResource)(nil)
)

var scheduledObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"date":                 types.StringType,
		"post_at_unix":         types.Int64Type,
		"scheduled_message_id": types.StringType,
		"text":                 types.StringType,
	},
}

type dailyScheduleResource struct {
	data *providerData
}

func NewDailyScheduleResource() resource.Resource {
	return &dailyScheduleResource{}
}

type dailyScheduleModel struct {
	ID            types.String `tfsdk:"id"`
	ChannelID     types.String `tfsdk:"channel_id"`
	Timezone      types.String `tfsdk:"timezone"`
	TimeOfDay     types.String `tfsdk:"time_of_day"`
	Days          types.Int64  `tfsdk:"days"`
	ContentType   types.String `tfsdk:"content_type"`
	JokeCategory  types.String `tfsdk:"joke_category"`
	MemeSubreddit types.String `tfsdk:"meme_subreddit"`
	StartDate     types.String `tfsdk:"start_date"`
	JoinChannel   types.Bool   `tfsdk:"join_channel"`
	Scheduled     types.List   `tfsdk:"scheduled"`
}

type scheduledEntry struct {
	Date        types.String `tfsdk:"date"`
	PostAtUnix  types.Int64  `tfsdk:"post_at_unix"`
	ScheduledID types.String `tfsdk:"scheduled_message_id"`
	Text        types.String `tfsdk:"text"`
}

func (r *dailyScheduleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_daily_schedule"
}

func (r *dailyScheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Batch-schedules a joke and/or meme to be posted to a Slack channel once per day, for up to 120 days, using Slack's scheduled messages. Re-apply periodically (or change `start_date`) to refill the queue.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Resource identifier (the channel ID).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"channel_id": schema.StringAttribute{
				MarkdownDescription: "Target Slack channel ID. Changing this recreates the schedule.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"timezone": schema.StringAttribute{
				MarkdownDescription: "IANA timezone name (e.g. `America/New_York`) that `time_of_day` is interpreted in. Daylight saving is handled automatically. Changing this recreates the schedule.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("UTC"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"time_of_day": schema.StringAttribute{
				MarkdownDescription: "Local time of day to post, in 24-hour `HH:MM` format. Changing this recreates the schedule.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("00:00"),
				Validators: []validator.String{
					stringvalidator.RegexMatches(timeOfDayRegex, "must be in 24-hour HH:MM format"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"days": schema.Int64Attribute{
				MarkdownDescription: "Number of consecutive days to schedule, starting at `start_date`. Slack only allows scheduling up to 120 days in advance.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(maxScheduleDays),
				Validators: []validator.Int64{
					int64validator.Between(1, maxScheduleDays),
				},
			},
			"content_type": schema.StringAttribute{
				MarkdownDescription: "What to post each day: `joke`, `meme`, or `both`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("joke"),
				Validators: []validator.String{
					stringvalidator.OneOf("joke", "meme", "both"),
				},
			},
			"joke_category": schema.StringAttribute{
				MarkdownDescription: "JokeAPI category (e.g. `Programming`, `Pun`, `Any`). Used when `content_type` is `joke` or `both`.",
				Optional:            true,
			},
			"meme_subreddit": schema.StringAttribute{
				MarkdownDescription: "Subreddit to pull memes from (e.g. `ProgrammerHumor`). Used when `content_type` is `meme` or `both`.",
				Optional:            true,
			},
			"start_date": schema.StringAttribute{
				MarkdownDescription: "First day to schedule, as `YYYY-MM-DD` in the configured timezone. Defaults to today. Changing this recreates the schedule (useful for refilling the queue).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"join_channel": schema.BoolAttribute{
				MarkdownDescription: "Whether the bot should auto-join the (public) channel before scheduling. Private channels must be invited manually.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"scheduled": schema.ListNestedAttribute{
				MarkdownDescription: "The messages currently scheduled by this resource.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"date": schema.StringAttribute{
							MarkdownDescription: "The local date the message will be posted (YYYY-MM-DD).",
							Computed:            true,
						},
						"post_at_unix": schema.Int64Attribute{
							MarkdownDescription: "Delivery time as a Unix timestamp.",
							Computed:            true,
						},
						"scheduled_message_id": schema.StringAttribute{
							MarkdownDescription: "Slack's scheduled message ID.",
							Computed:            true,
						},
						"text": schema.StringAttribute{
							MarkdownDescription: "The message body that will be posted.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (r *dailyScheduleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
	r.data = data
}

func (r *dailyScheduleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dailyScheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	desired, startDate, err := computeDesiredTimes(time.Now(), plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid schedule configuration", err.Error())
		return
	}

	if plan.JoinChannel.ValueBool() {
		if err := r.data.Slack.JoinChannel(ctx, plan.ChannelID.ValueString()); err != nil {
			resp.Diagnostics.AddWarning(
				"Could not auto-join channel",
				fmt.Sprintf("The bot could not join the channel automatically: %s. If posting fails, invite the bot manually with /invite.", err.Error()),
			)
		}
	}

	existing, err := r.existingByPostAt(ctx, plan.ChannelID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read existing scheduled messages", err.Error())
		return
	}

	entries, diagErr := r.scheduleDesired(ctx, plan, desired, existing)
	if diagErr != nil {
		resp.Diagnostics.AddError("Failed to schedule messages", diagErr.Error())
		return
	}

	plan.ID = plan.ChannelID
	plan.StartDate = types.StringValue(startDate)
	resp.Diagnostics.Append(setScheduled(ctx, &plan, entries)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dailyScheduleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state dailyScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pending, err := r.existingByID(ctx, state.ChannelID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read scheduled messages", err.Error())
		return
	}

	var prior []scheduledEntry
	resp.Diagnostics.Append(state.Scheduled.ElementsAs(ctx, &prior, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Keep only entries that are still pending in Slack (drop delivered ones).
	kept := make([]scheduledEntry, 0, len(prior))
	for _, e := range prior {
		if _, ok := pending[e.ScheduledID.ValueString()]; ok {
			kept = append(kept, e)
		}
	}

	resp.Diagnostics.Append(setScheduled(ctx, &state, kept)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *dailyScheduleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state dailyScheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	desired, startDate, err := computeDesiredTimes(time.Now(), plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid schedule configuration", err.Error())
		return
	}

	existing, err := r.existingByPostAt(ctx, plan.ChannelID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read existing scheduled messages", err.Error())
		return
	}

	desiredUnix := make(map[int64]struct{}, len(desired))
	for _, t := range desired {
		desiredUnix[t.Unix()] = struct{}{}
	}
	for unix, msg := range existing {
		if _, ok := desiredUnix[unix]; !ok {
			if err := r.data.Slack.DeleteScheduledMessage(ctx, plan.ChannelID.ValueString(), msg.ID); err != nil {
				resp.Diagnostics.AddError("Failed to cancel scheduled message", err.Error())
				return
			}
			delete(existing, unix)
		}
	}

	entries, diagErr := r.scheduleDesired(ctx, plan, desired, existing)
	if diagErr != nil {
		resp.Diagnostics.AddError("Failed to schedule messages", diagErr.Error())
		return
	}

	plan.ID = plan.ChannelID
	plan.StartDate = types.StringValue(startDate)
	resp.Diagnostics.Append(setScheduled(ctx, &plan, entries)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dailyScheduleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state dailyScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var entries []scheduledEntry
	resp.Diagnostics.Append(state.Scheduled.ElementsAs(ctx, &entries, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for _, e := range entries {
		if err := r.data.Slack.DeleteScheduledMessage(ctx, state.ChannelID.ValueString(), e.ScheduledID.ValueString()); err != nil {
			resp.Diagnostics.AddError("Failed to cancel scheduled message", err.Error())
			return
		}
	}
}

func (r *dailyScheduleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import by channel ID; the next read/apply reconciles the queue.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("channel_id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// scheduleDesired schedules content for each desired time that is not already
// present in `existing`, reusing existing scheduled messages where possible.
func (r *dailyScheduleResource) scheduleDesired(
	ctx context.Context,
	plan dailyScheduleModel,
	desired []time.Time,
	existing map[int64]client.ScheduledMessage,
) ([]scheduledEntry, error) {
	entries := make([]scheduledEntry, 0, len(desired))
	for _, t := range desired {
		if msg, ok := existing[t.Unix()]; ok {
			entries = append(entries, scheduledEntry{
				Date:        types.StringValue(t.Format(dateLayout)),
				PostAtUnix:  types.Int64Value(t.Unix()),
				ScheduledID: types.StringValue(msg.ID),
				Text:        types.StringValue(msg.Text),
			})
			continue
		}

		text, err := r.contentForDay(ctx, plan)
		if err != nil {
			return nil, err
		}
		id, err := r.data.Slack.ScheduleMessage(ctx, plan.ChannelID.ValueString(), t, text)
		if err != nil {
			return nil, err
		}
		entries = append(entries, scheduledEntry{
			Date:        types.StringValue(t.Format(dateLayout)),
			PostAtUnix:  types.Int64Value(t.Unix()),
			ScheduledID: types.StringValue(id),
			Text:        types.StringValue(text),
		})
	}
	return entries, nil
}

func (r *dailyScheduleResource) contentForDay(ctx context.Context, plan dailyScheduleModel) (string, error) {
	switch plan.ContentType.ValueString() {
	case "joke":
		return client.FetchJoke(ctx, r.data.HTTP, plan.JokeCategory.ValueString())
	case "meme":
		m, err := client.FetchMeme(ctx, r.data.HTTP, plan.MemeSubreddit.ValueString())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("*%s*\n%s", m.Title, m.URL), nil
	case "both":
		joke, err := client.FetchJoke(ctx, r.data.HTTP, plan.JokeCategory.ValueString())
		if err != nil {
			return "", err
		}
		m, err := client.FetchMeme(ctx, r.data.HTTP, plan.MemeSubreddit.ValueString())
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s\n\n*%s*\n%s", joke, m.Title, m.URL), nil
	default:
		return "", fmt.Errorf("unknown content_type %q", plan.ContentType.ValueString())
	}
}

func (r *dailyScheduleResource) existingByPostAt(ctx context.Context, channelID string) (map[int64]client.ScheduledMessage, error) {
	msgs, err := r.data.Slack.ListScheduledMessages(ctx, channelID)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]client.ScheduledMessage, len(msgs))
	for _, m := range msgs {
		out[m.PostAt] = m
	}
	return out, nil
}

func (r *dailyScheduleResource) existingByID(ctx context.Context, channelID string) (map[string]client.ScheduledMessage, error) {
	msgs, err := r.data.Slack.ListScheduledMessages(ctx, channelID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]client.ScheduledMessage, len(msgs))
	for _, m := range msgs {
		out[m.ID] = m
	}
	return out, nil
}

func computeDesiredTimes(now time.Time, plan dailyScheduleModel) ([]time.Time, string, error) {
	loc, err := time.LoadLocation(plan.Timezone.ValueString())
	if err != nil {
		return nil, "", fmt.Errorf("invalid timezone %q: %w", plan.Timezone.ValueString(), err)
	}

	hh, mm, err := parseTimeOfDay(plan.TimeOfDay.ValueString())
	if err != nil {
		return nil, "", err
	}

	var startY int
	var startM time.Month
	var startD int
	if plan.StartDate.IsNull() || plan.StartDate.IsUnknown() || plan.StartDate.ValueString() == "" {
		n := now.In(loc)
		startY, startM, startD = n.Date()
	} else {
		d, err := time.ParseInLocation(dateLayout, plan.StartDate.ValueString(), loc)
		if err != nil {
			return nil, "", fmt.Errorf("invalid start_date %q (want YYYY-MM-DD): %w", plan.StartDate.ValueString(), err)
		}
		startY, startM, startD = d.Date()
	}

	startStr := time.Date(startY, startM, startD, 0, 0, 0, 0, loc).Format(dateLayout)
	maxFuture := now.Add(maxScheduleDays * 24 * time.Hour)

	days := int(plan.Days.ValueInt64())
	out := make([]time.Time, 0, days)
	for i := 0; i < days; i++ {
		t := time.Date(startY, startM, startD+i, hh, mm, 0, 0, loc)
		if t.After(now) && !t.After(maxFuture) {
			out = append(out, t)
		}
	}
	return out, startStr, nil
}

func parseTimeOfDay(s string) (int, int, error) {
	parts := strings.SplitN(s, ":", 2)
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid time_of_day %q (want HH:MM)", s)
	}
	hh, err := strconv.Atoi(parts[0])
	if err != nil || hh < 0 || hh > 23 {
		return 0, 0, fmt.Errorf("invalid hour in time_of_day %q", s)
	}
	mm, err := strconv.Atoi(parts[1])
	if err != nil || mm < 0 || mm > 59 {
		return 0, 0, fmt.Errorf("invalid minute in time_of_day %q", s)
	}
	return hh, mm, nil
}

func setScheduled(ctx context.Context, m *dailyScheduleModel, entries []scheduledEntry) diag.Diagnostics {
	list, d := types.ListValueFrom(ctx, scheduledObjectType, entries)
	m.Scheduled = list
	return d
}
