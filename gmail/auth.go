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
	"sync"
	"sync/atomic"

	"github.com/pkg/browser"
	"golang.org/x/oauth2"
	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

func NewService(ctx context.Context, src oauth2.TokenSource) (*gmail.Service, error) {
	client := oauth2.NewClient(ctx, src)
	return gmail.NewService(ctx, option.WithHTTPClient(client))
}

func ReadOrCreateToken(ctx context.Context, config *oauth2.Config, path string) oauth2.TokenSource {
	return &indirectTokenSource{sync.OnceValue(func() oauth2.TokenSource {
		tok, err := tokenFromFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				slog.WarnContext(ctx, "Unable to read oauth token. Will try to create a new one.", "error", err)
			}
			// Note: We're not allowing this token to be refreshed. I find it hard to believe this CLI will run for over an hour.
			return &savingTokenSource{path: path, src: &memoizingTokenSource{src: webTokenSource{ctx, config}}}
		}
		return &savingTokenSource{path: path, last: tok, src: config.TokenSource(ctx, tok)}
	})}
}

type indirectTokenSource struct {
	f func() oauth2.TokenSource
}

func (s *indirectTokenSource) Token() (*oauth2.Token, error) {
	return s.f().Token()
}

func tokenFromFile(path string) (*oauth2.Token, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := new(oauth2.Token)
	err = json.NewDecoder(f).Decode(tok)
	return tok, err
}

type webTokenSource struct {
	ctx    context.Context
	config *oauth2.Config
}

func (s webTokenSource) Token() (*oauth2.Token, error) {
	ctx := s.ctx

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("failed to listen: %w", err)
	}
	defer listener.Close()

	port := listener.Addr().(*net.TCPAddr).Port
	redirectCfg := *s.config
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
		if err := res.err; err != nil {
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

type memoizingTokenSource struct {
	src oauth2.TokenSource

	done atomic.Bool
	m    sync.Mutex
	tok  *oauth2.Token
}

func (s *memoizingTokenSource) Token() (*oauth2.Token, error) {
	if s.done.Load() {
		return s.tok, nil
	}

	s.m.Lock()
	defer s.m.Unlock()

	if s.done.Load() {
		return s.tok, nil
	}

	ret, err := s.src.Token()
	if err != nil {
		return ret, err
	}

	s.tok = ret
	s.done.Store(true)
	return ret, nil
}

type savingTokenSource struct {
	path string
	src  oauth2.TokenSource

	m    sync.Mutex
	last *oauth2.Token
}

func (s *savingTokenSource) Token() (*oauth2.Token, error) {
	ret, err := s.src.Token()
	if err != nil {
		return ret, err
	}

	s.m.Lock()
	defer s.m.Unlock()
	if s.last == nil || s.last.Expiry != ret.Expiry {
		if s.last != nil {
			slog.Info("Token refreshed.")
		}
		s.last = ret
		if err := saveToken(s.path, ret); err != nil {
			slog.Warn("Could not save token.", "error", err)
		}
	}

	return ret, nil
}

func saveToken(path string, token *oauth2.Token) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(token)
}
