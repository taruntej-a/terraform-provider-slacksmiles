package client

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/slack-go/slack"
)

type Slack struct {
	api *slack.Client
}

func NewSlack(token string) *Slack {
	return &Slack{api: slack.New(token)}
}

type ScheduledMessage struct {
	ID     string
	PostAt int64
	Text   string
}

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

func (s *Slack) JoinChannel(ctx context.Context, channelID string) error {
	_, _, _, err := s.api.JoinConversationContext(ctx, channelID)
	if err != nil {
		return fmt.Errorf("joining channel %s: %w", channelID, err)
	}
	return nil
}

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

func (s *Slack) DeleteScheduledMessage(ctx context.Context, channelID, scheduledID string) error {
	_, err := s.api.DeleteScheduledMessageContext(ctx, &slack.DeleteScheduledMessageParameters{
		Channel:            channelID,
		ScheduledMessageID: scheduledID,
	})
	if err != nil {
		// A scheduled message that has already been sent (or is within the
		// short window before delivery) can no longer be cancelled. Slack
		// reports this as either "invalid_scheduled_message_id" or
		// "invalid_arguments". In both cases the desired end state (the
		// message is no longer queued by us) already holds, so treat it as a
		// successful no-op instead of failing the apply/destroy.
		switch err.Error() {
		case "invalid_scheduled_message_id", "invalid_arguments":
			return nil
		}
		return fmt.Errorf("deleting scheduled message %s: %w", scheduledID, err)
	}
	return nil
}
