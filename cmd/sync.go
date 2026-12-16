package cmd

import (
	"fmt"
	"os"

	"github.com/JeffFaer/inbox-at-home/bucket"
	"github.com/JeffFaer/inbox-at-home/gmail"
	"github.com/spf13/cobra"
	yaml "go.yaml.in/yaml/v3"
)

var sync = &cobra.Command{
	Use:   "sync [file]",
	Short: "Sync the given YAML filter file with your account's Gmail filters.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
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

		src := gmail.ReadOrCreateToken(cmd.Context(), oauth2Config(config), nil)
		svc, err := gmail.NewService(cmd.Context(), src)
		if err != nil {
			return fmt.Errorf("could not create Gmail service: %w", err)
		}

		return gmail.Sync(cmd.Context(), svc, filters)
	},
}

func init() {
	rootCmd.AddCommand(sync)
}
