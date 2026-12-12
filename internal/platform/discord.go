// Copyright (C) 2026 miku contributors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>.
//
// SPDX-License-Identifier: GPL-3.0

package platform

import (
	"context"
	"fmt"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/gateway"
)

// _ ensures that DiscordAdapter implements Adapter.
var _ Adapter = &DiscordAdapter{}

// DiscordAdapter is an [Adapter] for Discord.
type DiscordAdapter struct{}

// NewClient implements [Adapter]. Clients only request the guild
// messages intent.
func (*DiscordAdapter) NewClient(token string,
	opts ...bot.ConfigOpt) (*bot.Client, error) {
	c, err := disgo.New(token, append([]bot.ConfigOpt{
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(gateway.IntentGuildMessages),
		),
	}, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("failed to create client: %w", err)
	}

	return c, nil
}

// UpdateStatus implements [Adapter].
func (*DiscordAdapter) UpdateStatus(ctx context.Context, c *bot.Client,
	text string) error {
	return c.SetPresence(ctx, gateway.WithCustomActivity(text))
}

// NewDiscord returns an [Adapter] for Discord.
func NewDiscord() *DiscordAdapter {
	return &DiscordAdapter{}
}
