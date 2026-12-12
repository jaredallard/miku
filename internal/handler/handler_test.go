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

package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jaredallard/miku/internal/streamingproviders"
	"gotest.tools/v3/assert"
)

// testSongs returns a song shared from Spotify and its Apple Music
// alternative.
func testSongs() (song *streamingproviders.Song,
	alts []*streamingproviders.Song) {
	song = &streamingproviders.Song{
		Provider: streamingproviders.Info{
			Identifier: "spotify",
			Name:       "Spotify",
		},
		ProviderURL: "https://open.spotify.com/track/abc",
		Title:       "World is Mine",
		Artists:     []string{"ryo", "Hatsune Miku"},
		Duration:    254,
	}
	alt := &streamingproviders.Song{
		Provider: streamingproviders.Info{
			Identifier: "applemusic",
			Name:       "Apple Music",
		},
		ProviderURL: "https://music.apple.com/us/album/x?i=1",
	}

	return song, []*streamingproviders.Song{alt}
}

// testMessage returns a message that shares url along with some text.
func testMessage(url string) *discord.Message {
	return &discord.Message{
		ID:        10,
		ChannelID: 20,
		Content:   "listen to this: " + url,
		Author:    discord.User{ID: 30, Username: "miku"},
	}
}

// TestBuildSongMessage verifies that replies describe the song, carry
// the sharer's text without the URL, and list every provider on one
// line with alternatives first, without any buttons.
func TestBuildSongMessage(t *testing.T) {
	song, alts := testSongs()
	m := testMessage(song.ProviderURL)
	emojis := map[string]string{"spotify": "1", "applemusic": "2"}

	msg := buildSongMessage(emojis, m, []string{song.ProviderURL}, song, alts)

	assert.Equal(t, msg.Content, " > <@30>: listen to this")
	assert.Equal(t, len(msg.Components), 0)
	assert.Equal(t, len(msg.Embeds), 1)
	assert.Equal(t, msg.Embeds[0].Title, "World is Mine")
	assert.Equal(t, msg.Embeds[0].Description, "ryo, Hatsune Miku")
	assert.Equal(t, msg.Embeds[0].Footer.Text,
		"Spotify · Duration 4:14 · Shared by @miku")
	assert.DeepEqual(t, msg.Embeds[0].Fields, []discord.EmbedField{{
		Name: "Listen on",
		Value: "<:applemusic:2> [Apple Music](https://music.apple.com/us/album/x?i=1)" +
			" · <:spotify:1> [Spotify](https://open.spotify.com/track/abc)",
	}})
}

// TestBuildSongMessageEmojis verifies that providers without an emoji
// get a bare link, and that non-ID emojis are used as-is.
func TestBuildSongMessageEmojis(t *testing.T) {
	tests := []struct {
		name   string
		emojis map[string]string
		want   string
	}{
		{
			name: "no emojis",
			want: "[Apple Music](https://music.apple.com/us/album/x?i=1)" +
				" · [Spotify](https://open.spotify.com/track/abc)",
		},
		{
			name:   "literal emoji",
			emojis: map[string]string{"spotify": "🟢", "applemusic": "<:am:3>"},
			want: "<:am:3> [Apple Music](https://music.apple.com/us/album/x?i=1)" +
				" · 🟢 [Spotify](https://open.spotify.com/track/abc)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			song, alts := testSongs()
			msg := buildSongMessage(tc.emojis, testMessage(song.ProviderURL),
				[]string{song.ProviderURL}, song, alts)
			assert.Equal(t, msg.Embeds[0].Fields[0].Value, tc.want)
		})
	}
}

// TestReplyReference verifies that replies reference the original
// message without fail_if_not_exists, which Fluxer doesn't accept.
func TestReplyReference(t *testing.T) {
	m := testMessage("")
	m.GuildID = new(snowflake.ID(40))

	assert.DeepEqual(t, replyReference(m), &discord.MessageReference{
		MessageID: new(snowflake.ID(10)),
		ChannelID: new(snowflake.ID(20)),
		GuildID:   new(snowflake.ID(40)),
	})

	b, err := json.Marshal(replyReference(m))
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(string(b), "fail_if_not_exists"), string(b))
}
