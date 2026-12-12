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

// Package handler contains the main logic for handling chat messages
// on Discord and Fluxer.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/jaredallard/miku/internal/config"
	"github.com/jaredallard/miku/internal/streamingproviders"
	"github.com/jaredallard/miku/internal/streamingproviders/applemusic"
	"github.com/jaredallard/miku/internal/streamingproviders/spotify"
	"go.rgst.io/jaredallard/slogext/v2"
	"mvdan.cc/xurls/v2"
)

// ErrFailedToFindOriginal is returned when a URL could not be matched
// to a song on any provider.
var ErrFailedToFindOriginal = errors.New("failed to find original song")

// Handler contains the bot's configuration and the configured
// providers.
type Handler struct {
	c   *config.Config
	log slogext.Logger

	sps []streamingproviders.Provider
}

// New creates a new handler with the default set of providers enabled.
func New(ctx context.Context, conf *config.Config,
	logger slogext.Logger) (*Handler, error) {
	sps := make([]streamingproviders.Provider, 0)

	enabledProviders := []streamingproviders.NewProvider{
		spotify.New,
		applemusic.New,
	}
	for _, provider := range enabledProviders {
		sp, err := provider(ctx, logger, conf)
		if err != nil {
			return nil, fmt.Errorf("failed to create provider: %w", err)
		}

		logger.With("provider.id", sp.Info().Identifier).Info("enabled provider")
		sps = append(sps, sp)
	}

	return NewWithProviders(conf, logger, sps), nil
}

// NewWithProviders creates a new handler with the provided providers.
func NewWithProviders(conf *config.Config, logger slogext.Logger,
	sps []streamingproviders.Provider) *Handler {
	return &Handler{conf, logger, sps}
}

// EventHandler implements a [discordgo.EventHandler] for handling new
// messages being sent.
func (h *Handler) EventHandler(s *discordgo.Session, m *discordgo.MessageCreate) {
	ctx := context.Background()
	if m.ChannelID != h.c.Chat().ChannelID {
		return // Ignore things not in our channel.
	}

	if m.Author.Bot {
		return // Ignore bots.
	}

	h.log.With("message.contents", m.Content).Debug("observed message")

	urlx := xurls.Strict()
	urls := urlx.FindAllString(m.Content, -1)
	if len(urls) == 0 {
		h.log.Debug("no urls found in message")
		return
	}

	h.log.With("urls", urls).Debug("found urls")

	originalSong, alts, err := h.NewURL(ctx, urls[0])
	if err != nil {
		// If we're an error other than failing to find the original song at
		// all, report it to the user.
		if !errors.Is(err, ErrFailedToFindOriginal) {
			if err := s.MessageReactionAdd(m.ChannelID, m.ID, "❌"); err != nil {
				h.log.WithError(err).Error("failed to add reaction")
			}
			if _, err := s.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
				Content:   fmt.Sprintf("```go\nFailed to process %q: %v\n```", urls[0], err),
				Reference: replyReference(m),
			}); err != nil {
				h.log.WithError(err).Error("failed to notify user of failure reason")
			}
		}

		h.log.WithError(err).Error("failed to handle url")
		return
	}

	// Send a message back to the user.
	if err := h.sendMessage(s, m, urls, originalSong, alts); err != nil {
		h.log.WithError(err).Error("failed to send message")
		return
	}
}

// NewURL takes a URL and searches all enabled providers for it. It then
// searches all provides (minus the one the song was found on) and
// returns alternative streamingproviders where that song was found (the
// alternatives).
//
//nolint:gocritic // Why: Documented above.
func (h *Handler) NewURL(ctx context.Context, urlStr string) (*streamingproviders.Song,
	[]*streamingproviders.Song, error) {
	originalSong, alts := h.findAlts(ctx, urlStr)
	if originalSong == nil {
		return nil, nil, ErrFailedToFindOriginal
	}
	h.log.With(
		"song.isrc", originalSong.ISRC,
		"song.provider", originalSong.Provider.Identifier,
		"song.title", originalSong.Title,
		"song.artists", originalSong.Artists,
	).Info("found original song")
	if len(alts) == 0 {
		return originalSong, nil, nil
	}

	for _, alt := range alts {
		h.log.With(
			"song.provider", alt.Provider.Identifier,
			"song.title", alt.Title,
			"song.artists", alt.Artists,
		).Info("found alternative")
	}

	return originalSong, alts, nil
}

// replyReference returns a reference that replies to m.
//
// This is used instead of [discordgo.Message.Reference] because that
// sets fail_if_not_exists, which Fluxer doesn't support. Discord
// defaults it to true, so the behavior there is unchanged.
func replyReference(m *discordgo.MessageCreate) *discordgo.MessageReference {
	return &discordgo.MessageReference{
		MessageID: m.ID,
		ChannelID: m.ChannelID,
		GuildID:   m.GuildID,
	}
}

// emojiMarkup returns the markup for a provider's emoji. value is
// either a custom emoji ID, which is rendered with the provider's
// identifier as its name, or text that is returned as-is.
func emojiMarkup(identifier, value string) string {
	if value != "" && strings.Trim(value, "0123456789") == "" {
		return fmt.Sprintf("<:%s:%s>", identifier, value)
	}

	return value
}

// buildSongMessage builds the reply for a song shared in m. urls are
// the URLs found in m, which are stripped from any text sent along with
// the song. Links to each provider the song was found on are listed in
// a single embed field, next to the provider's emoji from emojis
// (keyed by provider identifier), rather than as buttons. This keeps
// the reply the same on every platform, as Fluxer doesn't support
// buttons.
func buildSongMessage(emojis map[string]string, m *discordgo.MessageCreate,
	urls []string, song *streamingproviders.Song,
	alts []*streamingproviders.Song) *discordgo.MessageSend {
	// Convert the duration into a human readable format.
	duration := fmt.Sprintf("%d:%02d", song.Duration/60, song.Duration%60)

	embed := &discordgo.MessageEmbed{
		Type:        discordgo.EmbedTypeRich,
		Title:       song.Title,
		Description: strings.Join(song.Artists, ", "),
		URL:         song.ProviderURL,
		Thumbnail: &discordgo.MessageEmbedThumbnail{
			URL:    song.AlbumArtURL,
			Height: 50,
			Width:  50,
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("%s · Duration %s · Shared by @%s",
				song.Provider.Name, duration, m.Author.Username),
		},
	}
	msg := &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{embed}}

	// Remove URLs from the original message and see if there's still
	// anything left. If so, we should send it with the message.
	content := m.Content
	for _, url := range urls {
		content = strings.Replace(content, url, "", 1)
	}
	content = strings.TrimSpace(content)
	content = strings.TrimSuffix(content, ":")

	if content != "" {
		msg.Content = fmt.Sprintf(" > %s: %s", m.Author.Mention(), content)
	}

	// Create a copy of alts with the original song. We want to show it at
	// the end of the message.
	songs := append([]*streamingproviders.Song{}, alts...)
	songs = append(songs, song)

	links := make([]string, 0, len(songs))
	for _, s := range songs {
		link := fmt.Sprintf("[%s](%s)", s.Provider.Name, s.ProviderURL)
		if emoji := emojiMarkup(s.Provider.Identifier,
			emojis[s.Provider.Identifier]); emoji != "" {
			link = emoji + " " + link
		}
		links = append(links, link)
	}
	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name:  "Listen on",
		Value: strings.Join(links, " · "),
	})

	return msg
}

// sendMessage sends a reply to the original message with information on
// the current song as well as alternatives.
func (h *Handler) sendMessage(s *discordgo.Session, m *discordgo.MessageCreate, urls []string,
	song *streamingproviders.Song, alts []*streamingproviders.Song) error {
	msg := buildSongMessage(h.c.Chat().Emojis, m, urls, song, alts)

	// encode to JSON so we can debug it easier
	b, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	h.log.With("message", string(b)).Debug("sending message")
	if _, err := s.ChannelMessageSendComplex(m.ChannelID, msg); err != nil {
		return fmt.Errorf("failed to send reply: %w", err)
	}

	h.log.With("message.id", m.ID).Debug("deleting original message")
	if err := s.ChannelMessageDelete(m.ChannelID, m.ID); err != nil {
		return fmt.Errorf("failed to delete original message: %w", err)
	}

	return nil
}

// findOriginalSongByURL iterates over all enabled providers and returns
// the first song that can be found on a provider. This function will
// return nil if no song can be found.
//
// !!! IMPORTANT: Can return nil. See function definition.
func (h *Handler) findOriginalSongByURL(ctx context.Context, urlStr string) *streamingproviders.Song {
	for _, sp := range h.sps {
		pinfo := sp.Info()
		plog := h.log.With("provider.id", pinfo.Identifier)

		u, err := url.Parse(urlStr)
		if err != nil {
			plog.WithError(err).Error("failed to parse url")
			continue
		}

		// If our provider has a hostname, make sure the URL matches it.
		if pinfo.URLHostname != "" && u.Hostname() != pinfo.URLHostname {
			plog.Debug("url doesn't match provider's hostname")
			continue
		}

		plog.Debug("looking for song via URL")

		song, err := sp.LookupSongByURL(ctx, u)
		if err == nil { // Found it.
			plog.Info("found song")
			return song
		}

		plog.WithError(err).Debug("provider failed to lookup song")
	}

	// Didn't find it after searching all enabled providers.
	return nil
}

// findAlts takes a URL and returns a list of all known songs for that
// URL across enabled providers.
//
//nolint:gocritic // Why: Documented above.
func (h *Handler) findAlts(ctx context.Context, urlStr string) (*streamingproviders.Song, []*streamingproviders.Song) {
	song := h.findOriginalSongByURL(ctx, urlStr)
	if song == nil {
		return nil, nil
	}

	// Search all of the providers (minus the one we found it on) for the
	// song and return all of the results.
	var alts []*streamingproviders.Song
	for _, sp := range h.sps {
		if sp.Info().Identifier == song.Provider.Identifier {
			continue
		}

		h.log.With("provider.id", sp.Info().Identifier).Debug("searching for alternative")
		alt, err := sp.Search(ctx, song)
		if err != nil {
			h.log.WithError(err).Debug("failed to search for song")
			continue
		}

		alts = append(alts, alt)
	}

	return song, alts
}
