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

// Package config contains miku's configuration, which is read from
// MIKU_ prefixed environment variables.
package config

import (
	"errors"
	"fmt"
	"maps"
	"reflect"

	"github.com/caarlos0/env/v11"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jaredallard/miku/internal/platform"
)

// prefix is prepended to every environment variable name.
const prefix = "MIKU_"

// Chat contains the credentials and channel for a chat platform.
type Chat struct {
	// Token is the bot token used to authenticate with the platform.
	Token string `env:"TOKEN"`

	// ChannelID is the channel where the bot should listen to messages
	// from.
	ChannelID snowflake.ID `env:"CHANNEL_ID"`

	// Emojis maps a provider's identifier (e.g., spotify) to the emoji
	// shown next to its links. Values are either a custom emoji ID or
	// text used as-is (e.g., a unicode emoji). Set as
	// "spotify=123,applemusic=456".
	Emojis map[string]string `env:"EMOJIS" envKeyValSeparator:"="`
}

// defaultDiscordEmojis are the Discord emojis used for providers that
// MIKU_DISCORD_EMOJIS doesn't set.
var defaultDiscordEmojis = map[string]string{
	"spotify":    "1170379904395771904",
	"applemusic": "1170380264711667822",
}

// defaultFluxerEmojis are the Fluxer emojis used for providers that
// MIKU_FLUXER_EMOJIS doesn't set.
var defaultFluxerEmojis = map[string]string{
	"spotify":    "1580437654405644334",
	"applemusic": "1580437654405644333",
}

// withDefaults returns emojis overlaid on defaults, so setting one
// provider's emoji keeps the others' defaults.
func withDefaults(defaults, emojis map[string]string) map[string]string {
	merged := maps.Clone(defaults)
	maps.Copy(merged, emojis)
	return merged
}

// Fluxer contains the configuration for Fluxer.
type Fluxer struct {
	Chat

	// InstanceURL is the origin of the Fluxer instance, used to discover
	// its API endpoints.
	InstanceURL string `env:"INSTANCE_URL" envDefault:"https://api.fluxer.app"`
}

// Spotify contains the configuration for the Spotify provider.
type Spotify struct {
	// ClientID is the client ID of the Spotify application.
	ClientID string `env:"CLIENT_ID"`

	// ClientSecret is the client secret of the Spotify application.
	ClientSecret string `env:"CLIENT_SECRET"`
}

// AppleMusic contains the configuration for the Apple Music provider.
type AppleMusic struct {
	// APIToken is the Apple Music developer token.
	APIToken string `env:"API_TOKEN"`
}

// Config is miku's configuration.
type Config struct {
	// Platform is the chat platform to connect to.
	Platform platform.Platform `env:"PLATFORM" envDefault:"discord"`

	// Discord is the configuration for Discord, used when Platform is
	// platform.Discord.
	Discord Chat `envPrefix:"DISCORD_"`

	// Fluxer is the configuration for Fluxer, used when Platform is
	// platform.Fluxer.
	Fluxer Fluxer `envPrefix:"FLUXER_"`

	// Spotify is the configuration for the Spotify provider.
	Spotify Spotify `envPrefix:"SPOTIFY_"`

	// AppleMusic is the configuration for the Apple Music provider.
	AppleMusic AppleMusic `envPrefix:"APPLE_MUSIC_"`
}

// Chat returns the chat configuration for the selected platform.
func (c *Config) Chat() Chat {
	if c.Platform == platform.Fluxer {
		return c.Fluxer.Chat
	}

	return c.Discord
}

// validate ensures that the selected platform is fully configured.
func (c *Config) validate() error {
	var errs []error

	// Platform's env variables use the upper-cased platform name.
	name := prefix + "DISCORD_"
	if c.Platform == platform.Fluxer {
		name = prefix + "FLUXER_"
	}

	chat := c.Chat()
	if chat.Token == "" {
		errs = append(errs, fmt.Errorf("%sTOKEN must be set", name))
	}

	if chat.ChannelID == 0 {
		errs = append(errs, fmt.Errorf("%sCHANNEL_ID must be set", name))
	}

	return errors.Join(errs...)
}

// parseSnowflake parses a snowflake ID (e.g., a channel ID) from an
// environment variable.
func parseSnowflake(v string) (any, error) {
	id, err := snowflake.Parse(v)
	if err != nil {
		return nil, fmt.Errorf("invalid ID %q: %w", v, err)
	}

	return id, nil
}

// New creates a Config from the provided environment variables, in
// "KEY=value" form as returned by [os.Environ].
func New(environ []string) (*Config, error) {
	c, err := env.ParseAsWithOptions[Config](env.Options{
		Prefix:      prefix,
		Environment: env.ToMap(environ),
		FuncMap: map[reflect.Type]env.ParserFunc{
			reflect.TypeFor[snowflake.ID](): parseSnowflake,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	c.Discord.Emojis = withDefaults(defaultDiscordEmojis, c.Discord.Emojis)
	c.Fluxer.Emojis = withDefaults(defaultFluxerEmojis, c.Fluxer.Emojis)

	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return &c, nil
}
