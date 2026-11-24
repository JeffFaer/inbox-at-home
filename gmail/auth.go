package gmail

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"

	"github.com/pkg/browser"
	"golang.org/x/oauth2"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

func NewService(ctx context.Context, config *oauth2.Config, tok *oauth2.Token) (*gmail.Service, error) {
	client := config.Client(ctx, tok)
	return gmail.NewService(ctx, option.WithHTTPClient(client))
}

func ReadOrCreateToken(ctx context.Context, config *oauth2.Config, path string) (*oauth2.Token, error) {
	tok, err := tokenFromFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.WarnContext(ctx, "Unable to read oauth token. Will try to create a new one.", "error", err)
		}

		tok, err = tokenFromWeb(ctx, config)
		if err != nil {
			return nil, fmt.Errorf("unable to create oauth token: %w", err)
		}
		if err := saveToken(path, tok); err != nil {
			slog.WarnContext(ctx, "Could not save token.", "error", err)
		}
	}
	return tok, nil
}

func tokenFromFile(file string) (*oauth2.Token, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := new(oauth2.Token)
	err = json.NewDecoder(f).Decode(tok)
	return tok, err
}

func tokenFromWeb(ctx context.Context, config *oauth2.Config) (*oauth2.Token, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("failed to listen: %w", err)
	}
	defer listener.Close()

	port := listener.Addr().(*net.TCPAddr).Port
	redirectCfg := *config
	redirectCfg.RedirectURL = fmt.Sprintf("http://127.0.0.1:%d/callback", port)

	type result struct {
		code string
		err  error
	}
	ch := make(chan result, 1)
	defer close(ch)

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
		ch <- result{code, err}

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
	})

	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			ch <- result{err: err}
		}
	}()
	defer srv.Shutdown(ctx)

	fmt.Println("Authenticating...")
	authURL := redirectCfg.AuthCodeURL(state,
		oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier),
	)
	if err := browser.OpenURL(authURL); err != nil {
		slog.WarnContext(ctx, "Failed to automatically open URL.", "error", err)
		fmt.Printf("Open this URL in your browser:\n%s\n", authURL)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.err != nil {
			return nil, err
		}
		return redirectCfg.Exchange(ctx, res.code, oauth2.VerifierOption(verifier))
	}
}

func generateRandomForURL(c int) string {
	buf := make([]byte, c)
	rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func saveToken(path string, token *oauth2.Token) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	json.NewEncoder(f).Encode(token)
	return nil
}
