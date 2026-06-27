terraform {
  required_providers {
    slacksmiles = {
      source = "tarunteja/slacksmiles"
    }
  }
}

provider "slacksmiles" {}

variable "channel_id" {
  description = "Target Slack channel ID"
  type        = string
}

resource "slacksmiles_daily_schedule" "demo" {
  channel_id   = var.channel_id
  days         = 2
  content_type = "meme"
  time_of_day  = "17:52"
  timezone     = "Asia/Kolkata"
}

output "scheduled" {
  value = slacksmiles_daily_schedule.demo.scheduled
}
