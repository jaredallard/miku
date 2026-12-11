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

// Package platform contains the chat platforms miku can run on and an
// [Adapter] for each that implements the behavior that differs between
// them.
//
// Fluxer exposes a Discord-compatible API, so miku reuses discordgo for
// both platforms. discordgo stores its endpoints in package-level
// variables, so a single process can only talk to one platform at a
// time.
package platform

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// Platform is a chat platform that miku can connect to.
type Platform string

// Contains all of the supported platforms.
const (
	// Discord is https://discord.com.
	Discord Platform = "discord"

	// Fluxer is https://fluxer.app, or a self-hosted instance of it.
	Fluxer Platform = "fluxer"
)

// UnmarshalText implements [encoding.TextUnmarshaler]. Names are case
// insensitive, and an empty name is treated as Discord.
func (p *Platform) UnmarshalText(text []byte) error {
	switch v := Platform(strings.ToLower(strings.TrimSpace(string(text)))); v {
	case "", Discord:
		*p = Discord
	case Fluxer:
		*p = Fluxer
	default:
		return fmt.Errorf("unknown platform %q (want %q or %q)", text,
			Discord, Fluxer)
	}

	return nil
}

// Link is a link to a song on a streaming provider.
type Link struct {
	// Name is the user friendly name of the provider.
	Name string

	// URL is the URL of the song on the provider.
	URL string

	// Emoji is the provider's Discord emoji.
	Emoji discordgo.ComponentEmoji
}

// Adapter implements the behavior that differs between platforms.
type Adapter interface {
	// NewSession creates a discordgo session that authenticates with the
	// provided bot token.
	NewSession(token string) (*discordgo.Session, error)

	// UpdateStatus sets the custom status of the bot. s must be open.
	UpdateStatus(s *discordgo.Session, text string) error

	// AddLinks adds links to msg, which must contain at least one embed.
	AddLinks(msg *discordgo.MessageSend, links []Link)
}
