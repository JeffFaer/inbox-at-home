package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/user"
	"strconv"
	"sync"
	"sync/atomic"

	keyring "github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

type Token struct {
	ClientID string `json:"client_id"`
	Token    *oauth2.Token
}

type TokenSource interface {
	Token() (*Token, error)
}

type TokenStore interface {
	Token() (*Token, error)
	Write(*Token) error
	Clear() error
}

type StringStore interface {
	Read() (string, error)
	Write(string) error
	Clear() error
}

type SerializingTokenStore struct {
	Delegate StringStore
}

func (ts SerializingTokenStore) Token() (*Token, error) {
	raw, err := ts.Delegate.Read()
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}

	tok := new(Token)
	if err := json.Unmarshal([]byte(raw), tok); err != nil {
		return nil, err
	}
	if tok == nil || tok.Token == nil {
		return nil, fmt.Errorf("raw token was valid JSON, but not a token")
	}
	return tok, nil
}

func (ts SerializingTokenStore) Write(tok *Token) error {
	s, err := Serialize(tok)
	if err != nil {
		return err
	}
	return ts.Delegate.Write(s)
}

func Serialize(tok *Token) (string, error) {
	b, err := json.Marshal(tok)
	return string(b), err
}

func (ts SerializingTokenStore) Clear() error {
	return ts.Delegate.Clear()
}

type keyringTokenStore struct {
	service, user string
}

func NewKeyringTokenStore(purpose string) TokenStore {
	return SerializingTokenStore{keyringTokenStore{keyringService + ":" + purpose, keyringUser}}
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

func (ts keyringTokenStore) Read() (string, error) {
	tok, err := keyring.Get(ts.service, ts.user)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return tok, err
}

func (ts keyringTokenStore) Write(token string) error {
	return keyring.Set(ts.service, ts.user, token)
}

func (ts keyringTokenStore) Clear() error {
	return keyring.Delete(ts.service, ts.user)
}

func ReadOrCreateToken(ctx context.Context, config *oauth2.Config, tokenStore TokenStore, src TokenSource) oauth2.TokenSource {
	return &indirectTokenSource{sync.OnceValue(func() TokenSource {
		tok, err := tokenStore.Token()
		if err != nil || tok == nil || tok.ClientID != config.ClientID {
			if err != nil {
				slog.Warn("Unable to read oauth token. Will try to create a new one.", "error", err)
			}
			// Note: We're not allowing this token to be refreshed. I find it hard to believe this CLI will run for over an hour.
			return &savingTokenSource{src: &memoizingTokenSource{src: src}, write: tokenStore.Write}
		}
		return &savingTokenSource{last: tok, src: &annotatingTokenSource{config.TokenSource(ctx, tok.Token), tok.ClientID}, write: tokenStore.Write}
	})}
}

type indirectTokenSource struct {
	f func() TokenSource
}

func (s *indirectTokenSource) Token() (*oauth2.Token, error) {
	tok, err := s.f().Token()
	if err != nil {
		return nil, err
	}
	return tok.Token, nil
}

type memoizingTokenSource struct {
	src TokenSource

	done atomic.Bool
	m    sync.Mutex
	tok  *Token
}

func (s *memoizingTokenSource) Token() (*Token, error) {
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

func (ts *annotatingTokenSource) Token() (*Token, error) {
	tok, err := ts.src.Token()
	if err != nil {
		return nil, err
	}
	return &Token{ts.clientID, tok}, nil
}

type savingTokenSource struct {
	src   TokenSource
	write func(*Token) error

	m    sync.Mutex
	last *Token
}

func (ts *savingTokenSource) Token() (*Token, error) {
	ret, err := ts.src.Token()
	if ret == nil || err != nil {
		return ret, err
	}

	ts.m.Lock()
	defer ts.m.Unlock()
	if ts.last == nil || ts.last.Token.Expiry != ret.Token.Expiry {
		if ts.last != nil {
			slog.Info("Token refreshed.", "client_id", ret.ClientID)
		}
		ts.last = ret
		if err := ts.write(ret); err != nil {
			slog.Warn("Could not save token.", "error", err)
		}
	}

	return ret, nil
}
