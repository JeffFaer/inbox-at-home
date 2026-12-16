package cmd

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/JeffFaer/inbox-at-home/gmail"
	"github.com/adrg/xdg"
	console "github.com/phsym/console-slog"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	slogctx "github.com/veqryn/slog-context"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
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
			c, err := setupConfig()
			if err != nil {
				return err
			}
			cfg = c

			setupLogging(cmd)

			return nil
		},
	}

	configFile string
	cfg        config
)

type config struct {
	ClientID     string `mapstructure:"client_id"`
	ClientSecret string `mapstructure:"client_secret"`
}

func setupConfig() (config, error) {
	viper := viper.New()
	viper.SetConfigType("yaml")
	viper.SetConfigFile(configFile)

	if err := viper.ReadInConfig(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return config{}, err
	}

	ret := config{
		ClientID:     defaultClientID,
		ClientSecret: defaultClientSecret,
	}
	if err := viper.Unmarshal(&ret); err != nil {
		return config{}, err
	}

	return ret, nil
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

func oauth2Config(cfg config) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     cfg.ClientID,
		Scopes:       gmail.Scopes,
		Endpoint:     google.Endpoint,
		ClientSecret: cfg.ClientSecret,
	}
}

func init() {
	dir, err := xdg.ConfigFile("")
	if err != nil {
		log.Fatal(err)
	}
	rootCmd.PersistentFlags().StringVar(&configFile, "config", filepath.Join(dir, "inbox-at-home", "config.yaml"), "Config file.")
}

func Execute(ctx context.Context) error {
	return rootCmd.ExecuteContext(ctx)
}
