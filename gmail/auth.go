package gmail

import (
	"context"

	"golang.org/x/oauth2"
	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

func NewService(ctx context.Context, src oauth2.TokenSource) (*gmail.Service, error) {
	client := oauth2.NewClient(ctx, src)
	return gmail.NewService(ctx, option.WithHTTPClient(client))
}
