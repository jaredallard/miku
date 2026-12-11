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
	"fmt"

	"github.com/bwmarrin/discordgo"
)

// _ ensures that DiscordAdapter implements Adapter.
var _ Adapter = &DiscordAdapter{}

// DiscordAdapter is an [Adapter] for Discord.
type DiscordAdapter struct{}

// NewSession implements [Adapter]. Sessions only request the guild
// messages intent.
func (*DiscordAdapter) NewSession(token string) (*discordgo.Session, error) {
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	s.Identify.Intents = discordgo.MakeIntent(discordgo.IntentsGuildMessages)
	return s, nil
}

// UpdateStatus implements [Adapter].
func (*DiscordAdapter) UpdateStatus(s *discordgo.Session, text string) error {
	return s.UpdateCustomStatus(text)
}

// AddLinks implements [Adapter] by adding a row of link buttons.
func (*DiscordAdapter) AddLinks(msg *discordgo.MessageSend, links []Link) {
	row := make([]discordgo.MessageComponent, 0, len(links))
	for _, l := range links {
		row = append(row, discordgo.Button{
			URL:   l.URL,
			Emoji: &l.Emoji,
			Style: discordgo.LinkButton,
		})
	}

	msg.Components = append(msg.Components, discordgo.ActionsRow{
		Components: row,
	})
}

// NewDiscord returns an [Adapter] for Discord.
func NewDiscord() *DiscordAdapter {
	return &DiscordAdapter{}
}
