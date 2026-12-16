package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/JeffFaer/inbox-at-home/gmail"
	myyaml "github.com/JeffFaer/inbox-at-home/yaml"
	"github.com/adrg/xdg"
	console "github.com/phsym/console-slog"
	"github.com/spf13/cobra"
	slogctx "github.com/veqryn/slog-context"
	yaml "go.yaml.in/yaml/v3"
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
			var err error
			config, err = readConfig()
			if err != nil {
				return err
			}

			setupLogging(cmd)

			return nil
		},
	}

	configFile string
	config     Config
)

type Config struct {
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	OauthToken   string `yaml:"token"`

	raw *yaml.Node `yaml:"-"`
}

var defaultConfig = Config{
	ClientID:     defaultClientID,
	ClientSecret: defaultClientSecret,
}

func readConfig() (Config, error) {
	f, err := os.Open(configFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defaultConfig, nil
		}
		return Config{}, err
	}
	defer f.Close()

	ret := defaultConfig
	ret.raw = new(yaml.Node)
	if err := myyaml.Decode(f, ret.raw, &ret); err != nil {
		return Config{}, err
	}

	return ret, nil
}

func writeConfig(config Config) error {
	if config.raw == nil {
		// Default config. Nothing to persist.
		return nil
	}

	original := defaultConfig
	if err := config.raw.Decode(&original); err != nil {
		return fmt.Errorf("could not decode original YAML content. How is this even possible?")
	}
	current := config
	current.raw = nil

	if original == current {
		// Nothing updated. Nothing to persist.
		return nil
	}

	cfg, err := myyaml.Update(config.raw, current, defaultConfig)
	if err != nil {
		return fmt.Errorf("manipulating YAML: %w", err)
	}

	if cfg == nil {
		slog.Warn("YAML manipulation found nothing to update even though original != current. How is this possible?", "original", original, "current", current)
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(configFile), 0600); err != nil {
		return fmt.Errorf("could not create directory for config file: %w", err)
	}

	f, err := os.OpenFile(configFile, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()

	if err := yaml.NewEncoder(f).Encode(cfg); err != nil {
		return err
	}
	return nil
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

func oauth2Config(cfg Config) *oauth2.Config {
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
	rootCmd.PersistentFlags().StringVar(&configFile, "config", filepath.Join(dir, "inbox-at-home", "config.yaml"), "Path to the config file.")
}

func Execute(ctx context.Context) error {
	return rootCmd.ExecuteContext(ctx)
}
