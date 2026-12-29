package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/JeffFaer/inbox-at-home/bucket"
	"github.com/JeffFaer/inbox-at-home/config"
	"github.com/JeffFaer/inbox-at-home/gmail"
	"github.com/JeffFaer/inbox-at-home/oauth"
	"github.com/spf13/cobra"
	yaml "go.yaml.in/yaml/v3"
	"golang.org/x/oauth2"
)

var sync = &cobra.Command{
	Use:   "sync [file]",
	Short: "Sync the given YAML filter file with your account's Gmail filters.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		path := args[0]
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		var buckets []bucket.Bucket
		if err := yaml.NewDecoder(f).Decode(&buckets); err != nil {
			return fmt.Errorf("could not parse %s: %w", path, err)
		}
		filters := bucket.Flatten(buckets)

		svc, err := gmail.NewService(ctx, gmailTokenSource(ctx, cfg))
		if err != nil {
			return fmt.Errorf("could not create Gmail service: %w", err)
		}

		return gmail.Sync(ctx, svc, filters)
	},
}

func gmailTokenSource(ctx context.Context, cfg config.Config) oauth2.TokenSource {
	var store oauth.TokenStore
	if cfg.OAuthToken != "" {
		store = oauth.SerializingTokenStore{Delegate: &configTokenStore{cfg}}
	} else {
		store = oauth.NewKeyringTokenStore("gmail")
	}
	oauthConfig := gmail.OAuthConfig(cfg)
	return oauth.ReadOrCreateToken(ctx, oauthConfig, store, oauth.NewWebTokenSource(ctx, oauthConfig))
}

func init() {
	rootCmd.AddCommand(sync)
}

type configTokenStore struct {
	config config.Config
}

func (ts *configTokenStore) Read() (string, error) {
	return ts.config.OAuthToken, nil
}

func (ts *configTokenStore) Write(token string) error {
	ts.config.OAuthToken = token
	return config.Write(configFile, defaultConfig, ts.config)
}

func (ts *configTokenStore) Clear() error {
	ts.config.OAuthToken = ""
	return config.Write(configFile, defaultConfig, ts.config)
}
