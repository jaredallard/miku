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
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/rest"
	"github.com/gorilla/websocket"
	"gotest.tools/v3/assert"
)

// fluxerTestToken is a bot token in Fluxer's "<application id>.<secret>"
// form.
const fluxerTestToken = "1580437654405644334.secret"

// gatewayPayload is a gateway message.
type gatewayPayload struct {
	Op   int             `json:"op"`
	Data json.RawMessage `json:"d,omitempty"`
	Type string          `json:"t,omitempty"`
	Seq  int             `json:"s,omitempty"`
}

// fakeFluxerGateway is a Fluxer instance that serves GET /gateway/bot
// and a gateway that records what clients send.
type fakeFluxerGateway struct {
	srv *httptest.Server

	// query receives the query of each gateway connection.
	query chan url.Values

	// identify receives the data of each Identify (op 2).
	identify chan json.RawMessage

	// presence receives the data of each Presence Update (op 3).
	presence chan json.RawMessage
}

// newFakeFluxerGateway starts a fakeFluxerGateway that is closed when t
// finishes.
func newFakeFluxerGateway(t *testing.T) *fakeFluxerGateway {
	t.Helper()

	f := &fakeFluxerGateway{
		query:    make(chan url.Values, 1),
		identify: make(chan json.RawMessage, 1),
		presence: make(chan json.RawMessage, 1),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/gateway/bot", func(w http.ResponseWriter,
		_ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		//nolint:errcheck // Why: Test server.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"url":    "ws" + strings.TrimPrefix(f.srv.URL, "http") + "/gateway",
			"shards": 1,
		})
	})
	mux.HandleFunc("/gateway", f.serveGateway)

	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)

	return f
}

// serveGateway says hello, waits for an Identify, sends READY, and then
// records Presence Updates until the client disconnects.
func (f *fakeFluxerGateway) serveGateway(w http.ResponseWriter,
	r *http.Request) {
	f.query <- r.URL.Query()

	conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close() //nolint:errcheck // Why: Best effort.

	if err := conn.WriteJSON(gatewayPayload{
		Op:   10,
		Data: json.RawMessage(`{"heartbeat_interval":45000}`),
	}); err != nil {
		return
	}

	for {
		var p gatewayPayload
		if err := conn.ReadJSON(&p); err != nil {
			return
		}

		switch p.Op {
		case 2:
			f.identify <- p.Data
			if err := conn.WriteJSON(gatewayPayload{
				Op:   0,
				Type: "READY",
				Seq:  1,
				Data: json.RawMessage(`{
					"v":1,
					"user":{"id":"1","username":"miku","bot":true},
					"guilds":[],
					"session_id":"session",
					"application":{"id":"1580437654405644334","flags":0}
				}`),
			}); err != nil {
				return
			}
		case 3:
			f.presence <- p.Data
		}
	}
}

// receive returns the next value from ch, failing t if none is sent
// in time.
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()

	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the client")
		panic("unreachable")
	}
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

// TestNewFluxer verifies that the REST API base is built from the
// discovered Fluxer instance and API version.
func TestNewFluxer(t *testing.T) {
	srv := fakeFluxer(t, `{"endpoints":{
		"api_public":"https://fluxer.example/api/",
		"media":"https://media.fluxer.example"
	}}`)

	f, err := NewFluxer(t.Context(), srv.Client(), srv.URL+"/")
	assert.NilError(t, err)
	assert.Equal(t, f.apiURL, "https://fluxer.example/api/v1")
}

// TestNewFluxerMissingAPI ensures that an instance without a public API
// endpoint is rejected rather than using an empty base URL.
func TestNewFluxerMissingAPI(t *testing.T) {
	srv := fakeFluxer(t, `{"endpoints":{}}`)

	_, err := NewFluxer(t.Context(), srv.Client(), srv.URL)
	assert.ErrorContains(t, err, "endpoints.api_public")
}

// TestFluxerRestGetGateway verifies that the gateway is found with the
// authenticated GET /gateway/bot, as Fluxer doesn't serve GET /gateway,
// and that REST requests use the "Bot" prefix.
func TestFluxerRestGetGateway(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/gateway/bot" {
				http.NotFound(w, r)
				return
			}

			if r.Header.Get("Authorization") != "Bot abc" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			//nolint:errcheck // Why: Test server.
			_, _ = w.Write([]byte(`{"url":"wss://gateway.fluxer.example"}`))
		}))
	t.Cleanup(srv.Close)

	r := fluxerRest{rest.New(rest.NewClient("abc",
		rest.WithURL(srv.URL+"/api/v1"),
		rest.WithHTTPClient(srv.Client()),
	))}

	g, err := r.GetGateway()
	assert.NilError(t, err)
	assert.Equal(t, g.URL, "wss://gateway.fluxer.example")
}

// TestFluxerClient verifies that Fluxer clients find the gateway with
// GET /gateway/bot, connect with Fluxer's API version and without
// compression, identify with the raw token, and set their status with
// custom_status.
func TestFluxerClient(t *testing.T) {
	gw := newFakeFluxerGateway(t)
	f := &FluxerAdapter{apiURL: gw.srv.URL + "/api/v1", hc: gw.srv.Client()}

	c, err := f.NewClient(fluxerTestToken,
		bot.WithCacheConfigOpts(cache.WithCaches(cache.FlagsNone)))
	assert.NilError(t, err)
	t.Cleanup(func() { c.Close(t.Context()) })

	assert.NilError(t, c.OpenGateway(t.Context()))

	q := receive(t, gw.query)
	assert.Equal(t, q.Get("v"), "1")
	assert.Equal(t, q.Get("encoding"), "json")
	assert.Equal(t, q.Get("compress"), "")

	var identify struct {
		Token string `json:"token"`
	}
	assert.NilError(t, json.Unmarshal(receive(t, gw.identify), &identify))
	assert.Equal(t, identify.Token, fluxerTestToken)

	assert.NilError(t, f.UpdateStatus(t.Context(), c, "hello"))
	var presence map[string]any
	assert.NilError(t, json.Unmarshal(receive(t, gw.presence), &presence))
	assert.DeepEqual(t, presence, map[string]any{
		"status":        "online",
		"custom_status": map[string]any{"text": "hello"},
	})
}

// TestFluxerPresenceUpdate verifies that Fluxer statuses are sent with
// custom_status, the shape Fluxer's gateway documents, rather than
// Discord's activities.
func TestFluxerPresenceUpdate(t *testing.T) {
	b, err := json.Marshal(newFluxerPresenceUpdate("hello"))
	assert.NilError(t, err)

	var got map[string]any
	assert.NilError(t, json.Unmarshal(b, &got))
	assert.DeepEqual(t, got, map[string]any{
		"status":        "online",
		"custom_status": map[string]any{"text": "hello"},
	})
}
