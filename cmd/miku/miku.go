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

// Package main implements the CLI wrapper for the miku Discord/Fluxer
// bot.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/jaredallard/miku/internal/config"
	"github.com/jaredallard/miku/internal/handler"
	"github.com/jaredallard/miku/internal/platform"
	"github.com/jaredallard/miku/internal/version"
	"go.rgst.io/jaredallard/slogext/v2"
)

// run starts the bot with the provided config and blocks until ctx is
// done.
func run(ctx context.Context, conf *config.Config,
	logger slogext.Logger) error {
	var pa platform.Adapter
	switch conf.Platform {
	case platform.Discord:
		pa = platform.NewDiscord()
	case platform.Fluxer:
		logger.With("fluxer.instance_url", conf.Fluxer.InstanceURL).
			Info("discovering fluxer instance")
		fa, err := platform.NewFluxer(ctx, http.DefaultClient,
			conf.Fluxer.InstanceURL)
		if err != nil {
			return fmt.Errorf("failed to configure fluxer: %w", err)
		}
		pa = fa
	default:
		return fmt.Errorf("unsupported platform %q", conf.Platform)
	}

	h, err := handler.New(ctx, conf, logger)
	if err != nil {
		return fmt.Errorf("failed to create handler: %w", err)
	}

	// miku doesn't read any state, so caches are disabled.
	client, err := pa.NewClient(conf.Chat().Token,
		bot.WithLogger(slog.New(logger.GetHandler())),
		bot.WithCacheConfigOpts(cache.WithCaches(cache.FlagsNone)),
		bot.WithEventListenerFunc(h.OnMessageCreate),
	)
	if err != nil {
		return fmt.Errorf("failed to create bot: %w", err)
	}

	logger.Info("starting bot")
	if err := client.OpenGateway(ctx); err != nil {
		return fmt.Errorf("failed to start bot: %w", err)
	}
	defer client.Close(context.WithoutCancel(ctx))

	status := fmt.Sprintf("Watching for music links (%s)", version.Version)
	if err := pa.UpdateStatus(ctx, client, status); err != nil {
		logger.WithError(err).Warn("failed to update status")
	}

	logger.Info("bot started")

	// exit on signals
	<-ctx.Done()

	logger.Info("shutting down")

	return nil
}

// main implements the miku CLI.
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt, syscall.SIGSEGV)
	defer cancel()

	logger := slogext.NewWithWriter(os.Stderr)
	logger.SetLevel(slogext.DebugLevel)

	conf, err := config.New(os.Environ())
	if err != nil {
		logger.WithError(err).Error("failed to load config")
		os.Exit(1) //nolint:gocritic // Why: Nothing to clean up yet.
	}

	logger = logger.With("platform", conf.Platform)
	logger.With("app.version", version.Version).Info("starting miku")

	if err := run(ctx, conf, logger); err != nil {
		logger.WithError(err).Error("miku failed")
		cancel()
		os.Exit(1) //nolint:gocritic // Why: cancel is called above.
	}
}
