package client
package client

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/slack-go/slack"
)

// Slack wraps the slack-go client with the narrow set of operations the
// provider needs.
type Slack struct {
	api *slack.Client
}

// NewSlack builds a Slack client from a bot token (xoxb-...).
func NewSlack(token string) *Slack {
	return &Slack{api: slack.New(token)}
}

// ScheduledMessage is a single pending scheduled message in a channel.
type ScheduledMessage struct {
	ID     string
	PostAt int64
	Text   string
}

// LookupChannelID resolves an existing channel name to its ID by paginating
// conversations.list. Name matching is exact and case-sensitive (Slack stores
// channel names lower-cased).
func (s *Slack) LookupChannelID(ctx context.Context, name string) (string, error) {
	cursor := ""
	for {
		channels, next, err := s.api.GetConversationsContext(ctx, &slack.GetConversationsParameters{
			Cursor:          cursor,
			ExcludeArchived: true,
			Limit:           200,
			Types:           []string{"public_channel", "private_channel"},
		})
		if err != nil {
			return "", fmt.Errorf("listing conversations: %w", err)
		}
		for _, c := range channels {
			if c.Name == name {
				return c.ID, nil
			}
		}
		if next == "" {
			return "", fmt.Errorf("channel %q not found (is the bot in the workspace and does it have channels:read / groups:read?)", name)
		}
		cursor = next
	}
}

// JoinChannel makes the bot a member of a public channel so it can post.
// Private channels cannot be joined via the API and must be invited manually.
func (s *Slack) JoinChannel(ctx context.Context, channelID string) error {
	_, _, _, err := s.api.JoinConversationContext(ctx, channelID)
	if err != nil {
		return fmt.Errorf("joining channel %s: %w", channelID, err)
	}
	return nil
}

// ScheduleMessage schedules text to be delivered to channelID at postAt.
// It returns the scheduled message ID.
func (s *Slack) ScheduleMessage(ctx context.Context, channelID string, postAt time.Time, text string) (string, error) {
	ts := strconv.FormatInt(postAt.Unix(), 10)
	_, scheduledID, err := s.api.ScheduleMessageContext(
		ctx,
		channelID,
		ts,
		slack.MsgOptionText(text, false),
	)
	if err != nil {
		return "", fmt.Errorf("scheduling message: %w", err)
	}
	return scheduledID, nil
}

// ListScheduledMessages returns all pending scheduled messages for a channel.
func (s *Slack) ListScheduledMessages(ctx context.Context, channelID string) ([]ScheduledMessage, error) {
	var out []ScheduledMessage
	cursor := ""
	for {
		msgs, next, err := s.api.GetScheduledMessagesContext(ctx, &slack.GetScheduledMessagesParameters{
			Channel: channelID,
			Cursor:  cursor,
			Limit:   200,
		})
		if err != nil {
			return nil, fmt.Errorf("listing scheduled messages: %w", err)
		}
		for _, m := range msgs {
			out = append(out, ScheduledMessage{
				ID:     m.ID,
				PostAt: int64(m.PostAt),
				Text:   m.Text,
			})
		}
		if next == "" {
			return out, nil
		}
		cursor = next
	}
}

// DeleteScheduledMessage cancels a pending scheduled message. A message that
// has already been delivered (or never existed) is treated as success.
func (s *Slack) DeleteScheduledMessage(ctx context.Context, channelID, scheduledID string) error {
	_, err := s.api.DeleteScheduledMessageContext(ctx, &slack.DeleteScheduledMessageParameters{
		Channel:            channelID,
		ScheduledMessageID: scheduledID,
	})
	if err != nil {
		// Already delivered or unknown id: nothing left to cancel.
		if err.Error() == "invalid_scheduled_message_id" {
			return nil
		}
		return fmt.Errorf("deleting scheduled message %s: %w", scheduledID, err)
	}
	return nil
}
