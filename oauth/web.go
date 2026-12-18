package oauth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"

	"github.com/pkg/browser"
	"golang.org/x/oauth2"
)

type webTokenSource struct {
	ctx    context.Context
	config *oauth2.Config
}

func NewWebTokenSource(ctx context.Context, config *oauth2.Config) TokenSource {
	return webTokenSource{ctx, config}
}

func (ts webTokenSource) Token() (*Token, error) {
	ctx := ts.ctx

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("failed to listen: %w", err)
	}
	defer listener.Close()

	port := listener.Addr().(*net.TCPAddr).Port
	redirectCfg := *ts.config
	redirectCfg.RedirectURL = fmt.Sprintf("http://127.0.0.1:%d/callback", port)

	type result struct {
		code string
		err  error
	}
	ch := make(chan result, 1)
	var sendResultOnce sync.Once
	sendResult := func(r result) {
		sendResultOnce.Do(func() { ch <- r })
	}

	verifier := oauth2.GenerateVerifier()
	state := generateRandomForURL(16)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		code, err := func() (string, error) {
			q := r.URL.Query()

			if errParam := q.Get("error"); errParam != "" {
				http.Error(w, "Authorization failed: "+errParam, http.StatusBadRequest)
				return "", fmt.Errorf("oauth error: %s", errParam)
			}
			if q.Get("state") != state {
				http.Error(w, "Invalid state.", http.StatusBadRequest)
				return "", fmt.Errorf("state mismatch")
			}

			code := q.Get("code")
			if code == "" {
				http.Error(w, "Missing authorization code", http.StatusBadRequest)
				return "", fmt.Errorf("missing code in callback")
			}

			return code, nil
		}()

		sendResult(result{code, err})
		if err == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!DOCTYPE html>
<html>
<head><meta charset="utf-8"><title>Authentication Complete</title></head>
<body>
  <p>Authentication complete. You can close this window.</p>
  <script>
    setTimeout(function () {
      try { window.close(); } catch (e) {}
    }, 300);
  </script>
</body>
</html>`)
		}
	})

	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			sendResult(result{err: err})
		}
	}()
	defer srv.Shutdown(ctx)

	fmt.Println("Authenticating...")
	authURL := redirectCfg.AuthCodeURL(state,
		//oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier),
	)
	fmt.Printf("Open this URL in your browser:\n%s\n", authURL)
	if err := browser.OpenURL(authURL); err != nil {
		slog.WarnContext(ctx, "Failed to automatically open URL.", "error", err)
		fmt.Printf("Open this URL in your browser:\n%s\n", authURL)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if err := res.err; err != nil {
			return nil, err
		}
		tok, err := redirectCfg.Exchange(ctx, res.code, oauth2.VerifierOption(verifier))
		if err != nil {
			return nil, err
		}
		return &Token{ts.config.ClientID, tok}, nil
	}
}

func generateRandomForURL(c int) string {
	buf := make([]byte, c)
	rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}
