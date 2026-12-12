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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// fluxerAPIVersion is the version of the Fluxer API that miku speaks,
// for both REST and the gateway.
const fluxerAPIVersion = "1"

// maxDiscoveryBody is the largest instance discovery document that
// NewFluxer will read.
const maxDiscoveryBody = 1 << 20 // 1 MiB.

// fluxerPresenceUpdate is Fluxer's Presence Update (op 3) gateway
// command. Unlike Discord, Fluxer sets custom statuses with
// custom_status rather than an activity.
type fluxerPresenceUpdate struct {
	Op   int                      `json:"op"`
	Data fluxerPresenceUpdateData `json:"d"`
}

// fluxerPresenceUpdateData is the data of a fluxerPresenceUpdate.
type fluxerPresenceUpdateData struct {
	Status       string             `json:"status"`
	CustomStatus fluxerCustomStatus `json:"custom_status"`
}

// fluxerCustomStatus is a Fluxer custom status.
type fluxerCustomStatus struct {
	Text string `json:"text"`
}

// newFluxerPresenceUpdate returns a command that marks the bot online
// with text as its custom status.
func newFluxerPresenceUpdate(text string) fluxerPresenceUpdate {
	return fluxerPresenceUpdate{
		Op: 3,
		Data: fluxerPresenceUpdateData{
			Status:       "online",
			CustomStatus: fluxerCustomStatus{Text: text},
		},
	}
}

// fluxerDiscovery is the subset of a Fluxer instance discovery document
// (/.well-known/fluxer) that miku uses.
type fluxerDiscovery struct {
	Endpoints struct {
		// APIPublic is the REST API base for bots, without a version.
		APIPublic string `json:"api_public"`

		// Media is the base URL for user content (avatars, etc.).
		Media string `json:"media"`
	} `json:"endpoints"`
}

// discoverFluxer fetches the discovery document for the Fluxer instance
// at instanceURL.
func discoverFluxer(ctx context.Context, hc *http.Client,
	instanceURL string) (*fluxerDiscovery, error) {
	u := strings.TrimSuffix(instanceURL, "/") + "/.well-known/fluxer"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create discovery request: %w", err)
	}

	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch %s: %w", u, err)
	}
	defer resp.Body.Close() //nolint:errcheck // Why: Best effort.

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch %s: unexpected status %s", u,
			resp.Status)
	}

	var d fluxerDiscovery
	body := io.LimitReader(resp.Body, maxDiscoveryBody)
	if err := json.NewDecoder(body).Decode(&d); err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", u, err)
	}

	if d.Endpoints.APIPublic == "" {
		return nil, errors.New("discovery document is missing endpoints.api_public")
	}

	return &d, nil
}

// setEndpoints points every string endpoint in discordgo at the
// provided API and CDN bases. Both must end with a "/".
//
// This mirrors the string variables in discordgo's endpoints.go. The
// function variables there are closures over these, so they don't need
// to be changed. When upgrading discordgo, check that file for new
// string variables.
func setEndpoints(api, cdn string) {
	discordgo.EndpointAPI = api
	discordgo.EndpointGuilds = api + "guilds/"
	discordgo.EndpointChannels = api + "channels/"
	discordgo.EndpointUsers = api + "users/"
	discordgo.EndpointGateway = api + "gateway"
	discordgo.EndpointGatewayBot = discordgo.EndpointGateway + "/bot"
	discordgo.EndpointWebhooks = api + "webhooks/"
	discordgo.EndpointStickers = api + "stickers/"
	discordgo.EndpointStageInstances = api + "stage-instances"
	discordgo.EndpointSKUs = api + "skus"
	discordgo.EndpointVoice = api + "/voice/"
	discordgo.EndpointVoiceRegions = discordgo.EndpointVoice + "regions"
	discordgo.EndpointNitroStickersPacks = api + "/sticker-packs"
	discordgo.EndpointGuildCreate = api + "guilds"
	discordgo.EndpointApplications = api + "applications"
	discordgo.EndpointOAuth2 = api + "oauth2/"
	discordgo.EndpointOAuth2Applications = discordgo.EndpointOAuth2 +
		"applications"
	discordgo.EndpointOauth2 = discordgo.EndpointOAuth2
	discordgo.EndpointOauth2Applications = discordgo.EndpointOAuth2Applications

	discordgo.EndpointCDN = cdn
	discordgo.EndpointCDNAttachments = cdn + "attachments/"
	discordgo.EndpointCDNAvatars = cdn + "avatars/"
	discordgo.EndpointCDNIcons = cdn + "icons/"
	discordgo.EndpointCDNSplashes = cdn + "splashes/"
	discordgo.EndpointCDNChannelIcons = cdn + "channel-icons/"
	discordgo.EndpointCDNBanners = cdn + "banners/"
	discordgo.EndpointCDNGuilds = cdn + "guilds/"
	discordgo.EndpointCDNRoleIcons = cdn + "role-icons/"
}

// _ ensures that FluxerAdapter implements Adapter.
var _ Adapter = &FluxerAdapter{}

// FluxerAdapter is an [Adapter] for Fluxer. Create it with NewFluxer,
// which points discordgo at the Fluxer instance.
type FluxerAdapter struct{}

// NewSession implements [Adapter]. Fluxer's REST API takes
// "Bot <token>" like Discord, but its gateway wants the raw token in
// Identify. Fluxer has no intents.
func (*FluxerAdapter) NewSession(token string) (*discordgo.Session, error) {
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	s.Identify.Token = token
	return s, nil
}

// UpdateStatus implements [Adapter]. discordgo can only send Discord's
// activity based presence, so Fluxer's is written to the gateway
// directly.
func (*FluxerAdapter) UpdateStatus(s *discordgo.Session, text string) error {
	return s.GatewayWriteStruct(newFluxerPresenceUpdate(text))
}

// AddLinks implements [Adapter]. Fluxer doesn't support message
// components, so each link is added as a field on the first embed.
func (*FluxerAdapter) AddLinks(msg *discordgo.MessageSend, links []Link) {
	embed := msg.Embeds[0]
	for _, l := range links {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:   l.Name,
			Value:  fmt.Sprintf("[Open in %s](%s)", l.Name, l.URL),
			Inline: true,
		})
	}
}

// NewFluxer returns an [Adapter] for the Fluxer instance at instanceURL
// (e.g., https://api.fluxer.app), using the instance's discovery
// document to find its API and media endpoints.
//
// This changes discordgo's package-level state, so it affects every
// discordgo session in the process. It must be called once, before
// creating a session, and the process can't talk to Discord afterwards.
func NewFluxer(ctx context.Context, hc *http.Client,
	instanceURL string) (*FluxerAdapter, error) {
	d, err := discoverFluxer(ctx, hc, instanceURL)
	if err != nil {
		return nil, err
	}

	api := strings.TrimSuffix(d.Endpoints.APIPublic, "/") +
		"/v" + fluxerAPIVersion + "/"

	// Fall back to the API base if the instance doesn't advertise a
	// media endpoint. miku doesn't use the CDN, so this only keeps
	// discordgo from building Discord URLs.
	cdn := strings.TrimSuffix(d.Endpoints.Media, "/") + "/"
	if d.Endpoints.Media == "" {
		cdn = api
	}

	// The gateway URL is built from APIVersion when connecting.
	discordgo.APIVersion = fluxerAPIVersion
	discordgo.EndpointDiscord = strings.TrimSuffix(d.Endpoints.APIPublic, "/") +
		"/"
	setEndpoints(api, cdn)

	// discordgo's Open finds the gateway with Discord's unauthenticated
	// GET /gateway, which Fluxer doesn't serve. GET /gateway/bot returns
	// the same "url" field, so use it instead.
	discordgo.EndpointGateway = discordgo.EndpointGatewayBot

	return &FluxerAdapter{}, nil
}
