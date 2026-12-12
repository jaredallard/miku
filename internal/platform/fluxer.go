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

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
)

// fluxerAPIVersion is the version of the Fluxer API that miku speaks,
// for both REST and the gateway.
const fluxerAPIVersion = 1

// maxDiscoveryBody is the largest instance discovery document that
// NewFluxer will read.
const maxDiscoveryBody = 1 << 20 // 1 MiB.

// fluxerPresenceUpdate is the data of Fluxer's Presence Update (op 3)
// gateway command. Unlike Discord, Fluxer sets custom statuses with
// custom_status rather than an activity.
type fluxerPresenceUpdate struct {
	Status       string             `json:"status"`
	CustomStatus fluxerCustomStatus `json:"custom_status"`
}

// fluxerCustomStatus is a Fluxer custom status.
type fluxerCustomStatus struct {
	Text string `json:"text"`
}

// newFluxerPresenceUpdate returns a presence that marks the bot online
// with text as its custom status.
func newFluxerPresenceUpdate(text string) fluxerPresenceUpdate {
	return fluxerPresenceUpdate{
		Status:       "online",
		CustomStatus: fluxerCustomStatus{Text: text},
	}
}

// fluxerDiscovery is the subset of a Fluxer instance discovery document
// (/.well-known/fluxer) that miku uses.
type fluxerDiscovery struct {
	Endpoints struct {
		// APIPublic is the REST API base for bots, without a version.
		APIPublic string `json:"api_public"`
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

// fluxerRest is a [rest.Rest] for Fluxer.
//
// disgo finds the gateway with Discord's unauthenticated GET /gateway,
// which Fluxer doesn't serve. GET /gateway/bot returns the same "url"
// field, so GetGateway uses it instead.
type fluxerRest struct {
	rest.Rest
}

// GetGateway implements [rest.Gateway] with GET /gateway/bot.
func (r fluxerRest) GetGateway(opts ...rest.RequestOpt) (*discord.Gateway,
	error) {
	gb, err := r.GetGatewayBot(opts...)
	if err != nil {
		return nil, err
	}

	return &discord.Gateway{URL: gb.URL}, nil
}

// _ ensures that FluxerAdapter implements Adapter.
var _ Adapter = &FluxerAdapter{}

// FluxerAdapter is an [Adapter] for a Fluxer instance. Create it with
// NewFluxer.
type FluxerAdapter struct {
	// apiURL is the versioned REST API base, without a trailing "/".
	apiURL string

	// hc is used for REST requests.
	hc *http.Client
}

// NewClient implements [Adapter]. Fluxer has no intents. Its gateway
// only compresses with zstd when also sent stream=1, which disgo
// doesn't send, so compression is disabled. disgo already sends the
// token as Fluxer expects: "Bot <token>" for REST and the raw token in
// Identify.
func (f *FluxerAdapter) NewClient(token string,
	opts ...bot.ConfigOpt) (*bot.Client, error) {
	r := fluxerRest{rest.New(rest.NewClient(token,
		rest.WithURL(f.apiURL),
		rest.WithHTTPClient(f.hc),
	))}

	c, err := disgo.New(token, append([]bot.ConfigOpt{
		bot.WithRest(r),
		bot.WithGatewayConfigOpts(
			gateway.WithVersion(fluxerAPIVersion),
			gateway.WithCompression(gateway.CompressionNone),
		),
	}, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("failed to create client: %w", err)
	}

	return c, nil
}

// UpdateStatus implements [Adapter]. disgo can only send Discord's
// activity based presence, so Fluxer's is sent as raw data.
func (*FluxerAdapter) UpdateStatus(ctx context.Context, c *bot.Client,
	text string) error {
	if !c.HasGateway() {
		return discord.ErrNoGateway
	}

	b, err := json.Marshal(newFluxerPresenceUpdate(text))
	if err != nil {
		return fmt.Errorf("failed to marshal presence: %w", err)
	}

	return c.Gateway.Send(ctx, gateway.OpcodePresenceUpdate,
		gateway.MessageDataUnknown(b))
}

// NewFluxer returns an [Adapter] for the Fluxer instance at instanceURL
// (e.g., https://api.fluxer.app), using the instance's discovery
// document to find its API endpoint. hc is used for discovery and REST
// requests.
func NewFluxer(ctx context.Context, hc *http.Client,
	instanceURL string) (*FluxerAdapter, error) {
	d, err := discoverFluxer(ctx, hc, instanceURL)
	if err != nil {
		return nil, err
	}

	return &FluxerAdapter{
		apiURL: fmt.Sprintf("%s/v%d", strings.TrimSuffix(d.Endpoints.APIPublic, "/"),
			fluxerAPIVersion),
		hc: hc,
	}, nil
}
