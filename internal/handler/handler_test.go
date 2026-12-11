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
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/jaredallard/miku/internal/platform"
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
			Emoji:      discordgo.ComponentEmoji{ID: "1"},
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
			Emoji:      discordgo.ComponentEmoji{ID: "2"},
		},
		ProviderURL: "https://music.apple.com/us/album/x?i=1",
	}

	return song, []*streamingproviders.Song{alt}
}

// testMessage returns a message that shares url along with some text.
func testMessage(url string) *discordgo.MessageCreate {
	return &discordgo.MessageCreate{Message: &discordgo.Message{
		ID:        "10",
		ChannelID: "20",
		Content:   "listen to this: " + url,
		Author:    &discordgo.User{ID: "30", Username: "miku"},
	}}
}

// fakeAdapter is a [platform.Adapter] that records the links it was
// asked to add.
type fakeAdapter struct {
	platform.Adapter

	links []platform.Link
}

// AddLinks implements [platform.Adapter].
func (f *fakeAdapter) AddLinks(_ *discordgo.MessageSend,
	links []platform.Link) {
	f.links = links
}

// TestBuildSongMessage verifies that replies describe the song, carry
// the sharer's text without the URL, and link to every provider with
// alternatives first.
func TestBuildSongMessage(t *testing.T) {
	song, alts := testSongs()
	m := testMessage(song.ProviderURL)
	pa := &fakeAdapter{}

	msg := buildSongMessage(pa, m, []string{song.ProviderURL}, song, alts)

	assert.Equal(t, msg.Content, " > <@30>: listen to this")
	assert.Equal(t, len(msg.Embeds), 1)
	assert.Equal(t, msg.Embeds[0].Title, "World is Mine")
	assert.Equal(t, msg.Embeds[0].Description, "ryo, Hatsune Miku")
	assert.Equal(t, msg.Embeds[0].Footer.Text,
		"Spotify · Duration 4:14 · Shared by @miku")

	assert.DeepEqual(t, pa.links, []platform.Link{
		{
			Name:  "Apple Music",
			URL:   "https://music.apple.com/us/album/x?i=1",
			Emoji: discordgo.ComponentEmoji{ID: "2"},
		},
		{
			Name:  "Spotify",
			URL:   "https://open.spotify.com/track/abc",
			Emoji: discordgo.ComponentEmoji{ID: "1"},
		},
	})
}

// TestReplyReference verifies that replies reference the original
// message without fail_if_not_exists, which Fluxer doesn't accept.
func TestReplyReference(t *testing.T) {
	m := testMessage("")
	m.GuildID = "40"

	assert.DeepEqual(t, replyReference(m), &discordgo.MessageReference{
		MessageID: "10",
		ChannelID: "20",
		GuildID:   "40",
	})
}
