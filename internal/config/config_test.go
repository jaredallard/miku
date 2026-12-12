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

package config

import (
	"testing"

	"github.com/jaredallard/miku/internal/platform"
	"gotest.tools/v3/assert"
)

// TestNewDiscord verifies that Discord is the default platform and that
// every MIKU_ variable is read into the matching field.
func TestNewDiscord(t *testing.T) {
	c, err := New([]string{
		"MIKU_DISCORD_TOKEN=dtoken",
		"MIKU_DISCORD_CHANNEL_ID=123",
		"MIKU_SPOTIFY_CLIENT_ID=sid",
		"MIKU_SPOTIFY_CLIENT_SECRET=ssecret",
		"MIKU_APPLE_MUSIC_API_TOKEN=atoken",
	})
	assert.NilError(t, err)

	assert.DeepEqual(t, *c, Config{
		Platform: platform.Discord,
		Discord: Chat{
			Token:     "dtoken",
			ChannelID: 123,
			Emojis:    defaultDiscordEmojis,
		},
		Fluxer: Fluxer{
			Chat:        Chat{Emojis: defaultFluxerEmojis},
			InstanceURL: "https://api.fluxer.app",
		},
		Spotify:    Spotify{ClientID: "sid", ClientSecret: "ssecret"},
		AppleMusic: AppleMusic{APIToken: "atoken"},
	})
	assert.DeepEqual(t, c.Chat(), c.Discord)
}

// TestNewFluxer verifies that selecting Fluxer reads the MIKU_FLUXER_
// variables and returns them from Chat.
func TestNewFluxer(t *testing.T) {
	c, err := New([]string{
		"MIKU_PLATFORM=fluxer",
		"MIKU_FLUXER_TOKEN=ftoken",
		"MIKU_FLUXER_CHANNEL_ID=456",
		"MIKU_FLUXER_INSTANCE_URL=https://fluxer.example",
		"MIKU_FLUXER_EMOJIS=spotify=9",
	})
	assert.NilError(t, err)

	assert.Equal(t, c.Platform, platform.Fluxer)
	assert.Equal(t, c.Fluxer.InstanceURL, "https://fluxer.example")
	assert.DeepEqual(t, c.Chat(), Chat{
		Token:     "ftoken",
		ChannelID: 456,
		Emojis: map[string]string{
			"spotify":    "9",
			"applemusic": defaultFluxerEmojis["applemusic"],
		},
	})
}

// TestNewDiscordEmojis verifies that configured Discord emojis override
// only the defaults they name, and that values may contain colons.
func TestNewDiscordEmojis(t *testing.T) {
	c, err := New([]string{
		"MIKU_DISCORD_TOKEN=dtoken",
		"MIKU_DISCORD_CHANNEL_ID=123",
		"MIKU_DISCORD_EMOJIS=spotify=<:sp:9>",
	})
	assert.NilError(t, err)

	assert.DeepEqual(t, c.Discord.Emojis, map[string]string{
		"spotify":    "<:sp:9>",
		"applemusic": defaultDiscordEmojis["applemusic"],
	})
}

// TestNewErrors verifies that configs which can't run the bot are
// rejected with an error naming the problem.
func TestNewErrors(t *testing.T) {
	tests := []struct {
		name    string
		environ []string
		wantErr string
	}{
		{
			name:    "unknown platform",
			environ: []string{"MIKU_PLATFORM=matrix"},
			wantErr: `unknown platform "matrix"`,
		},
		{
			name:    "missing discord token",
			environ: []string{"MIKU_DISCORD_CHANNEL_ID=123"},
			wantErr: "MIKU_DISCORD_TOKEN must be set",
		},
		{
			// Discord credentials must not satisfy Fluxer.
			name: "missing fluxer channel",
			environ: []string{
				"MIKU_PLATFORM=fluxer",
				"MIKU_FLUXER_TOKEN=ftoken",
				"MIKU_DISCORD_CHANNEL_ID=123",
			},
			wantErr: "MIKU_FLUXER_CHANNEL_ID must be set",
		},
		{
			name: "invalid channel id",
			environ: []string{
				"MIKU_DISCORD_TOKEN=dtoken",
				"MIKU_DISCORD_CHANNEL_ID=general",
			},
			wantErr: `invalid ID "general"`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(tc.environ)
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}
