package cmd

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/JeffFaer/inbox-at-home/config"
	"github.com/adrg/xdg"
	console "github.com/phsym/console-slog"
	"github.com/spf13/cobra"
	slogctx "github.com/veqryn/slog-context"
)

// https://developers.google.com/identity/protocols/oauth2#installed
// > The process results in a client ID and, in some cases, a client secret,
// > which you embed in the source code of your application. (In this context,
// > the client secret is obviously not treated as a secret.)
//
// :shrug:
var (
	// Treat these as constants. They're going to be overridden at compile time
	// with ldflags.
	defaultClientID     = "unknown"
	defaultClientSecret = "unknown"
)

var (
	rootCmd = &cobra.Command{
		Use:   "inbox-at-home",
		Short: "A tool to help manage your Gmail filters in a somewhat convoluted manner.",
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			cfg = defaultConfig
			if err := config.Read(configFile, &cfg); err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}

			setupLogging(cmd)

			return nil
		},
	}

	configFile string
	cfg        config.Config
)

var defaultConfig = config.Config{
	ClientID:     defaultClientID,
	ClientSecret: defaultClientSecret,
}

func setupLogging(cmd *cobra.Command) {
	var h slog.Handler
	h = console.NewHandler(os.Stderr, &console.HandlerOptions{
		TimeFormat: time.RFC3339,
	})
	h = slogctx.NewHandler(h, nil)
	slog.SetDefault(slog.New(h))

	ctx := slogctx.NewCtx(cmd.Context(), slog.Default())
	cmd.SetContext(ctx)
}

func init() {
	dir, err := xdg.ConfigFile("")
	if err != nil {
		log.Fatal(err)
	}
	rootCmd.PersistentFlags().StringVar(&configFile, "config", filepath.Join(dir, "inbox-at-home", "config.yaml"), "Path to the config file.")
}

func Execute(ctx context.Context) error {
	return rootCmd.ExecuteContext(ctx)
}
