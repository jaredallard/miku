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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bwmarrin/discordgo"
	"gotest.tools/v3/assert"
)

// restoreEndpoints resets discordgo's package-level endpoints to their
// current values when t finishes, so tests that change them stay
// hermetic.
func restoreEndpoints(t *testing.T) {
	t.Helper()

	version := discordgo.APIVersion
	discordURL := discordgo.EndpointDiscord
	api := discordgo.EndpointAPI
	cdn := discordgo.EndpointCDN
	t.Cleanup(func() {
		discordgo.APIVersion = version
		discordgo.EndpointDiscord = discordURL
		setEndpoints(api, cdn)
	})
}

// fakeFluxer starts a server that serves body as its Fluxer discovery
// document.
func fakeFluxer(t *testing.T, body string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/.well-known/fluxer" {
				http.NotFound(w, r)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body)) //nolint:errcheck // Why: Test server.
		}))
	t.Cleanup(srv.Close)

	return srv
}

// TestUnmarshalText verifies that platform names are recognized
// regardless of case and that an empty name defaults to Discord.
func TestUnmarshalText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Platform
	}{
		{name: "empty", in: "", want: Discord},
		{name: "discord", in: "discord", want: Discord},
		{name: "fluxer", in: "fluxer", want: Fluxer},
		{name: "mixed case and spaces", in: " Fluxer ", want: Fluxer},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got Platform
			err := got.UnmarshalText([]byte(tc.in))
			assert.NilError(t, err)
			assert.Equal(t, got, tc.want)
		})
	}
}

// TestUnmarshalTextUnknown verifies that an unsupported platform is
// rejected.
func TestUnmarshalTextUnknown(t *testing.T) {
	var p Platform
	err := p.UnmarshalText([]byte("matrix"))
	assert.ErrorContains(t, err, `unknown platform "matrix"`)
}

// TestNewFluxer verifies that discordgo's REST, gateway and CDN
// endpoints, and the gateway API version, point at the discovered
// Fluxer instance.
func TestNewFluxer(t *testing.T) {
	restoreEndpoints(t)
	srv := fakeFluxer(t, `{"endpoints":{
		"api_public":"https://fluxer.example/api",
		"media":"https://media.fluxer.example"
	}}`)

	_, err := NewFluxer(t.Context(), srv.Client(), srv.URL+"/")
	assert.NilError(t, err)

	assert.Equal(t, discordgo.APIVersion, "1")
	assert.Equal(t, discordgo.EndpointAPI, "https://fluxer.example/api/v1/")
	assert.Equal(t, discordgo.EndpointGatewayBot,
		"https://fluxer.example/api/v1/gateway/bot")
	// Fluxer doesn't serve GET /gateway, which Open uses.
	assert.Equal(t, discordgo.EndpointGateway, discordgo.EndpointGatewayBot)
	assert.Equal(t, discordgo.EndpointChannelMessages("1"),
		"https://fluxer.example/api/v1/channels/1/messages")
	assert.Equal(t, discordgo.EndpointMessageReaction("1", "2", "x", "@me"),
		"https://fluxer.example/api/v1/channels/1/messages/2/reactions/x/@me")
	assert.Equal(t, discordgo.EndpointCDN, "https://media.fluxer.example/")
}

// TestNewFluxerMissingAPI ensures that an instance without a
// public API endpoint is rejected rather than leaving discordgo
// pointed at an empty base URL.
func TestNewFluxerMissingAPI(t *testing.T) {
	restoreEndpoints(t)
	srv := fakeFluxer(t, `{"endpoints":{}}`)

	_, err := NewFluxer(t.Context(), srv.Client(), srv.URL)
	assert.ErrorContains(t, err, "endpoints.api_public")
	assert.Equal(t, discordgo.EndpointDiscord, "https://discord.com/")
}

// TestFluxerNewSession verifies that Fluxer sessions identify with the
// raw token while still using the "Bot" prefix for REST requests.
func TestFluxerNewSession(t *testing.T) {
	s, err := (&FluxerAdapter{}).NewSession("abc")
	assert.NilError(t, err)
	assert.Equal(t, s.Identify.Token, "abc")
	assert.Equal(t, s.Token, "Bot abc")
}

// TestDiscordNewSession verifies that Discord sessions use the "Bot"
// prefix everywhere and only request the guild messages intent.
func TestDiscordNewSession(t *testing.T) {
	s, err := NewDiscord().NewSession("abc")
	assert.NilError(t, err)
	assert.Equal(t, s.Identify.Token, "Bot abc")
	assert.Equal(t, s.Identify.Intents,
		discordgo.MakeIntent(discordgo.IntentsGuildMessages))
}

// TestIdentifyProperties ensures that sessions send identify properties
// without discordgo's original "$" prefixes, which Fluxer rejects with
// close code 4002. This relies on the patched discordgo in
// third_party/discordgo.
func TestIdentifyProperties(t *testing.T) {
	s, err := (&FluxerAdapter{}).NewSession("abc")
	assert.NilError(t, err)

	b, err := json.Marshal(s.Identify)
	assert.NilError(t, err)

	var got struct {
		Properties map[string]any `json:"properties"`
	}
	assert.NilError(t, json.Unmarshal(b, &got))
	assert.DeepEqual(t, got.Properties, map[string]any{
		"os":      s.Identify.Properties.OS,
		"browser": s.Identify.Properties.Browser,
		"device":  "",
	})
}

// testLinks returns links to a song on two providers.
func testLinks() []Link {
	return []Link{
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
	}
}

// TestDiscordAddLinks verifies that Discord links are a single row of
// link buttons, in order, with each provider's emoji.
func TestDiscordAddLinks(t *testing.T) {
	msg := &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{{Title: "song"}},
	}
	NewDiscord().AddLinks(msg, testLinks())

	assert.Equal(t, len(msg.Embeds[0].Fields), 0)
	assert.Equal(t, len(msg.Components), 1)
	row, ok := msg.Components[0].(discordgo.ActionsRow)
	assert.Assert(t, ok, "component is %T, want ActionsRow", msg.Components[0])

	assert.DeepEqual(t, row.Components, []discordgo.MessageComponent{
		discordgo.Button{
			URL:   "https://music.apple.com/us/album/x?i=1",
			Emoji: &discordgo.ComponentEmoji{ID: "2"},
			Style: discordgo.LinkButton,
		},
		discordgo.Button{
			URL:   "https://open.spotify.com/track/abc",
			Emoji: &discordgo.ComponentEmoji{ID: "1"},
			Style: discordgo.LinkButton,
		},
	})
}

// TestFluxerAddLinks verifies that Fluxer links, which can't be
// buttons, are added in order as embed fields with markdown links.
func TestFluxerAddLinks(t *testing.T) {
	msg := &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{{Title: "song"}},
	}
	(&FluxerAdapter{}).AddLinks(msg, testLinks())

	assert.Equal(t, len(msg.Components), 0)
	assert.DeepEqual(t, msg.Embeds[0].Fields, []*discordgo.MessageEmbedField{
		{
			Name:   "Apple Music",
			Value:  "[Open in Apple Music](https://music.apple.com/us/album/x?i=1)",
			Inline: true,
		},
		{
			Name:   "Spotify",
			Value:  "[Open in Spotify](https://open.spotify.com/track/abc)",
			Inline: true,
		},
	})
}

// TestFluxerPresenceUpdate verifies that Fluxer statuses are sent as a
// Presence Update with custom_status, the shape Fluxer's gateway
// documents, rather than Discord's activities.
func TestFluxerPresenceUpdate(t *testing.T) {
	b, err := json.Marshal(newFluxerPresenceUpdate("hello"))
	assert.NilError(t, err)

	var got map[string]any
	assert.NilError(t, json.Unmarshal(b, &got))
	assert.DeepEqual(t, got, map[string]any{
		"op": float64(3),
		"d": map[string]any{
			"status":        "online",
			"custom_status": map[string]any{"text": "hello"},
		},
	})
}
