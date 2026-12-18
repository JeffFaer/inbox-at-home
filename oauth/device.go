package oauth

import (
	"context"
	"fmt"

	"github.com/pkg/browser"
	"golang.org/x/oauth2"
)

type deviceTokenSource struct {
	ctx    context.Context
	config *oauth2.Config
}

func NewDeviceTokenSource(ctx context.Context, config *oauth2.Config) TokenSource {
	return deviceTokenSource{ctx, config}
}

func (ts deviceTokenSource) Token() (*Token, error) {
	fmt.Println("Authenticating...")
	resp, err := ts.config.DeviceAuth(ts.ctx)
	if err != nil {
		return nil, err
	}

	fmt.Printf("Please enter %q in %s\n", resp.UserCode, resp.VerificationURI)
	_ = browser.OpenURL(resp.VerificationURI)

	tok, err := ts.config.DeviceAccessToken(ts.ctx, resp)
	if err != nil {
		return nil, err
	}

	return &Token{ts.config.ClientID, tok}, nil
}
