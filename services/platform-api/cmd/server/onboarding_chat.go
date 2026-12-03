package main

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/mark8ly/platform-api/internal/account"
	"github.com/mark8ly/platform-api/internal/onboarding"
	"github.com/mark8ly/platform-api/internal/outbox"
	"github.com/mark8ly/platform-api/internal/rocketchat"
	"github.com/mark8ly/platform-api/internal/slack"
	"github.com/mark8ly/platform-api/pkg/config"
)

// operatorNoticesEnabled reports whether signup and store-deleted notices
// are queued at all. Slack wins when both channels are configured.
func operatorNoticesEnabled(cfg *config.Config) bool {
	return cfg.SlackNoticesEnabled || cfg.RocketChatEnabled
}

// notDelivered keeps an event retryable on a replica that cannot deliver it,
// e.g. briefly during a rolling enablement.
func notDelivered(context.Context, json.RawMessage) error {
	return errors.New("operator notices: delivery is not enabled on this replica")
}

func onboardingChatHandler(cfg *config.Config) (outbox.Handler, error) {
	switch {
	case cfg.SlackNoticesEnabled:
		post, err := slack.NewPoster(cfg.SlackWebhookURL, nil)
		if err != nil {
			return nil, err
		}
		return onboarding.NewSlackSignupHandler(post), nil
	case cfg.RocketChatEnabled:
		return onboarding.NewRocketChatHandler(onboarding.RocketChatConfig{
			URL: cfg.RocketChatURL, UserID: cfg.RocketChatUserID,
			Token: cfg.RocketChatToken, RoomID: cfg.RocketChatRoomID,
		})
	default:
		return notDelivered, nil
	}
}

// deletedNoticeHandler mirrors onboardingChatHandler for the "account
// deleted" notice: the same channel, a different message.
func deletedNoticeHandler(cfg *config.Config) (outbox.Handler, error) {
	switch {
	case cfg.SlackNoticesEnabled:
		post, err := slack.NewPoster(cfg.SlackWebhookURL, nil)
		if err != nil {
			return nil, err
		}
		return account.NewSlackTenantDeletedNoticeHandler(post), nil
	case cfg.RocketChatEnabled:
		post, err := rocketchat.NewPoster(rocketchat.Config{
			URL: cfg.RocketChatURL, UserID: cfg.RocketChatUserID,
			Token: cfg.RocketChatToken, RoomID: cfg.RocketChatRoomID,
		})
		if err != nil {
			return nil, err
		}
		return account.NewTenantDeletedNoticeHandler(post), nil
	default:
		return notDelivered, nil
	}
}
