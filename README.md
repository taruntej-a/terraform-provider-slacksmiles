# terraform-provider-slacksmiles

> [!WARNING]
> This provider is **not yet available on Terraform Registry**.
> For now, use it **locally** with Terraform dev overrides.
> Registry publishing is in progress and will be available soon.

A Terraform provider that schedules daily jokes and/or memes into a Slack channel using Slack's [scheduled messages](https://api.slack.com/messaging/scheduling). Define your fun-delivery schedule as code, `terraform apply`, and let the queue fill itself for up to 120 days in advance.

## Features

- Batch-schedule one message per day, up to **120 days** ahead (Slack's limit).
- Post a **joke**, a **meme**, or **both** each day.
- Pick the **timezone** and **local time of day** to post (DST handled automatically).
- Optionally **auto-join** public channels before scheduling.
- Look up a channel **ID by name** with the `slacksmiles_channel` data source.

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.0
- [Go](https://go.dev/dl/) >= 1.25 (to build from source)
- A Slack **bot token** (`xoxb-...`)

### Slack app scopes

Create a Slack app with a bot token that has at least:

| Scope | Used for |
| ----- | -------- |
| `chat:write` | Scheduling / cancelling messages |
| `channels:join` | `join_channel = true` on public channels |
| `channels:read`, `groups:read` | `slacksmiles_channel` lookup, listing scheduled messages |

The bot must be a **member** of the target channel. Public channels can be auto-joined; private channels must be invited manually (`/invite @yourbot`).

## Provider configuration

### Current status

- Registry install is not ready yet.
- Use the local provider workflow in [Testing against Slack with dev overrides](#testing-against-slack-with-dev-overrides).

```hcl
terraform {
  required_providers {
    slacksmiles = {
        source = "taruntej-a/slacksmiles"
    }
  }
}

provider "slacksmiles" {
  # Optional. Falls back to the SLACK_TOKEN environment variable.
  # slack_token = "xoxb-..."
}
```

| Argument | Type | Required | Description |
| -------- | ---- | -------- | ----------- |
| `slack_token` | string (sensitive) | No | Slack bot token. Defaults to the `SLACK_TOKEN` environment variable. |

The recommended approach is to export the token instead of hardcoding it:

```bash
export SLACK_TOKEN=xoxb-your-token
```

## Resource: `slacksmiles_daily_schedule`

```hcl
resource "slacksmiles_daily_schedule" "demo" {
  channel_id   = "C0XXXXXXX"
  days         = 30
  content_type = "joke"
  time_of_day  = "17:30"
  timezone     = "Asia/Kolkata"
}
```

### Arguments

| Argument | Type | Default | Description |
| -------- | ---- | ------- | ----------- |
| `channel_id` | string | — (required) | Target Slack channel ID. Changing forces replacement. |
| `timezone` | string | `UTC` | IANA timezone name (e.g. `America/New_York`). Changing forces replacement. |
| `time_of_day` | string | `00:00` | Local time to post, 24-hour `HH:MM`. Changing forces replacement. |
| `days` | number | `120` | Consecutive days to schedule (1–120). |
| `content_type` | string | `joke` | One of `joke`, `meme`, or `both`. |
| `joke_category` | string | — | JokeAPI category (e.g. `Programming`, `Pun`, `Any`). |
| `meme_subreddit` | string | — | Subreddit to pull memes from (e.g. `ProgrammerHumor`). |
| `start_date` | string | today | First day to schedule, `YYYY-MM-DD` in `timezone`. Changing forces replacement. |
| `join_channel` | bool | `true` | Auto-join the (public) channel before scheduling. |

### Attributes

| Attribute | Description |
| --------- | ----------- |
| `id` | Resource identifier (the channel ID). |
| `scheduled` | List of currently scheduled messages, each with `date`, `post_at_unix`, `scheduled_message_id`, and `text`. |

### Refilling the queue

Slack only allows scheduling 120 days out. Re-run `terraform apply` periodically (or bump `start_date`) to top up the queue as days roll by. Already-scheduled days are detected and left untouched.

## Data source: `slacksmiles_channel`

Resolve a channel ID from its name so you don't have to hardcode it:

```hcl
data "slacksmiles_channel" "general" {
  name = "general"
}

resource "slacksmiles_daily_schedule" "demo" {
  channel_id = data.slacksmiles_channel.general.id
  # ...
}
```

| Argument | Type | Required | Description |
| -------- | ---- | -------- | ----------- |
| `name` | string | Yes | Channel name without the leading `#`. |

| Attribute | Description |
| --------- | ----------- |
| `id` | The resolved Slack channel ID. |

## Building locally

```bash
make build   # builds ./terraform-provider-slacksmiles
make vet
make fmt
```

### Testing against Slack with dev overrides

Point Terraform at your local binary so you can `apply` without publishing. Add to `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
      "registry.terraform.io/taruntej-a/slacksmiles" = "/path/to/SlackSmiles"
  }
  direct {}
}
```

Then (note: **skip `terraform init`** when using dev overrides):

```bash
make build
export SLACK_TOKEN=xoxb-...
cd examples
terraform apply
terraform destroy
```

See [examples/main.tf](examples/main.tf) for a runnable example.

## Makefile targets

| Target | Description |
| ------ | ----------- |
| `build` | Compile the provider binary. |
| `install` | Build and copy into the local Terraform plugin directory. |
| `vet` | `go vet ./...` |
| `fmt` | `gofmt -s -w .` |
| `test` | Run unit tests. |
| `testacc` | Run acceptance tests (`TF_ACC=1`, hits real Slack). |
| `clean` | Remove the built binary. |
