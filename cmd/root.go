package cmd

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/JeffFaer/inbox-at-home/gmail"
	console "github.com/phsym/console-slog"
	"github.com/spf13/cobra"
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
			setupLogging(cmd)

			return nil
		},
	}
)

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

func oauth2Config() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     defaultClientID,
		Scopes:       gmail.Scopes,
		Endpoint:     google.Endpoint,
		ClientSecret: defaultClientSecret,
	}
}

func Execute(ctx context.Context) error {
	return rootCmd.ExecuteContext(ctx)
}
