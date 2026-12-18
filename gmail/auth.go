package gmail

import (
	"context"

	"github.com/JeffFaer/inbox-at-home/config"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

func NewService(ctx context.Context, src oauth2.TokenSource) (*gmail.Service, error) {
	client := oauth2.NewClient(ctx, src)
	return gmail.NewService(ctx, option.WithHTTPClient(client))
}

func OAuthConfig(cfg config.Config) *oauth2.Config {
	return &oauth2.Config{
		Endpoint:     google.Endpoint,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		Scopes:       scopes,
	}
}

var scopes = []string{
	gmail.GmailSettingsFiltersScope,
	gmail.GmailLabelsReadonlyScope,
	gmail.GmailLabelsCreateScope,
}
