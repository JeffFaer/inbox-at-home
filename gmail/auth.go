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
	"os/user"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/pkg/browser"
	keyring "github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

func NewService(ctx context.Context, src oauth2.TokenSource) (*gmail.Service, error) {
	client := oauth2.NewClient(ctx, src)
	return gmail.NewService(ctx, option.WithHTTPClient(client))
}

type TokenStore interface {
	ReadToken() (string, error)
	WriteToken(string) error
}

func ReadOrCreateToken(ctx context.Context, config *oauth2.Config, tokenStore TokenStore) oauth2.TokenSource {
	if tokenStore == nil {
		tokenStore = keyringTokenStore{keyringService, keyringUser}
	}
	return &indirectTokenSource{sync.OnceValue(func() tokenSource {
		tok, err := readToken(tokenStore)
		if err != nil || tok.ClientID != config.ClientID {
			if err != nil && !errors.Is(err, keyring.ErrNotFound) {
				slog.WarnContext(ctx, "Unable to read oauth token. Will try to create a new one.", "error", err)
			}
			// Note: We're not allowing this token to be refreshed. I find it hard to believe this CLI will run for over an hour.
			return &savingTokenSource{src: &memoizingTokenSource{src: webTokenSource{ctx, config}}, write: tokenStore.WriteToken}
		}
		return &savingTokenSource{last: &tok, src: &annotatingTokenSource{config.TokenSource(ctx, tok.Token), tok.ClientID}, write: tokenStore.WriteToken}
	})}
}

type authToken struct {
	ClientID string `json:"client_id"`
	Token    *oauth2.Token
}

type tokenSource interface {
	Token() (authToken, error)
}

type indirectTokenSource struct {
	f func() tokenSource
}

func (s *indirectTokenSource) Token() (*oauth2.Token, error) {
	tok, err := s.f().Token()
	if err != nil {
		return nil, err
	}
	return tok.Token, nil
}

func readToken(s TokenStore) (authToken, error) {
	raw, err := s.ReadToken()
	if err != nil {
		return authToken{}, err
	}

	var tok authToken
	if err := json.Unmarshal([]byte(raw), &tok); err != nil {
		return authToken{}, err
	}
	if tok == (authToken{}) || *tok.Token == (oauth2.Token{}) {
		return authToken{}, fmt.Errorf("raw token was valid JSON, but not a token")
	}
	return tok, nil
}

func writeToken(write func(string) error, token authToken) error {
	b, err := json.Marshal(token)
	if err != nil {
		return err
	}
	return write(string(b))
}

type webTokenSource struct {
	ctx    context.Context
	config *oauth2.Config
}

func (s webTokenSource) Token() (authToken, error) {
	ctx := s.ctx

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return authToken{}, fmt.Errorf("failed to listen: %w", err)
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
		return authToken{}, ctx.Err()
	case res := <-ch:
		if err := res.err; err != nil {
			return authToken{}, err
		}
		tok, err := redirectCfg.Exchange(ctx, res.code, oauth2.VerifierOption(verifier))
		if err != nil {
			return authToken{}, err
		}
		return authToken{s.config.ClientID, tok}, nil
	}
}

func generateRandomForURL(c int) string {
	buf := make([]byte, c)
	rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

type memoizingTokenSource struct {
	src tokenSource

	done atomic.Bool
	m    sync.Mutex
	tok  authToken
}

func (s *memoizingTokenSource) Token() (authToken, error) {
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

type annotatingTokenSource struct {
	src      oauth2.TokenSource
	clientID string
}

func (s *annotatingTokenSource) Token() (authToken, error) {
	tok, err := s.src.Token()
	if err != nil {
		return authToken{}, err
	}
	return authToken{s.clientID, tok}, nil
}

type savingTokenSource struct {
	src   tokenSource
	write func(string) error

	m    sync.Mutex
	last *authToken
}

func (s *savingTokenSource) Token() (authToken, error) {
	ret, err := s.src.Token()
	if err != nil {
		return ret, err
	}

	s.m.Lock()
	defer s.m.Unlock()
	if s.last == nil || s.last.Token.Expiry != ret.Token.Expiry {
		if s.last != nil {
			slog.Info("Token refreshed.")
		}
		s.last = &ret
		if err := writeToken(s.write, ret); err != nil {
			slog.Warn("Could not save token.", "error", err)
		}
	}

	return ret, nil
}

type keyringTokenStore struct {
	service, user string
}

const keyringService = "inbox-at-home"

var keyringUser = func() string {
	u, err := user.Current()
	if err == nil && u.Username != "" {
		return u.Username
	}

	slog.Warn("Couldn't determine current user.", "error", err)
	if v := os.Getenv("USER"); v != "" {
		// Linux
		return v
	}
	if v := os.Getenv("USERNAME"); v != "" {
		// Windows
		return v
	}
	if v := os.Getuid(); v != -1 {
		return strconv.Itoa(v)
	}
	return "unknown"
}()

func (s keyringTokenStore) ReadToken() (string, error) {
	return keyring.Get(s.service, s.user)
}

func (s keyringTokenStore) WriteToken(token string) error {
	return keyring.Set(s.service, s.user, token)
}
