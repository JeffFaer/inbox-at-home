package cmd

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"github.com/JeffFaer/inbox-at-home/oauth"
	"github.com/google/go-github/v92/github"
	"github.com/pkg/browser"
	"github.com/spf13/cobra"
	"golang.org/x/crypto/nacl/box"
	"golang.org/x/oauth2"
	ghauth "golang.org/x/oauth2/github"
)

const (
	inboxAtHomeAppID    = 6274898
	inboxAtHomeClientID = "Iv23livWszuwQuBsoF76"
	inboxAtHomeSlug     = "inbox-at-home"
)

var (
	authorizeGitHub = &cobra.Command{
		Use:   "authorize-github [url]",
		Short: "Create or update GitHub secrets that facilitate the shared sync workflow.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if !gmailOAuthToken && !githubRefreshToken {
				slog.InfoContext(ctx, "Nothing to do!")
				return nil
			}

			repo, err := parseGitHubURL(args[0])
			if err != nil {
				return err
			}

			oauthConfig := &oauth2.Config{
				Endpoint: ghauth.Endpoint,
				ClientID: inboxAtHomeClientID,
			}
			tokenStore := oauth.NewKeyringTokenStore("github")
			src := oauth.ReadOrCreateToken(ctx, oauthConfig, tokenStore, oauth.NewDeviceTokenSource(ctx, oauthConfig))
			httpClient := oauth2.NewClient(ctx, src)
			c, err := github.NewClient(github.WithHTTPClient(httpClient))
			if err != nil {
				return fmt.Errorf("could not create GitHub client: %w", err)
			}

			client := githubClient{client: c}

			for {
				if err := client.checkAppInstalled(ctx, repo); err != nil {
					if errors.Is(err, errAppNotInstalled) {
						url := fmt.Sprintf("https://github.com/apps/%s/installations/new", inboxAtHomeSlug)
						fmt.Printf("GitHub App %s does not have access to %s.\n", inboxAtHomeSlug, repo)
						fmt.Printf("Please visit the following URL to install it: %s\n", url)
						fmt.Println("Press Enter after completing installation...")
						if err := browser.OpenURL(url); err != nil {
							slog.Warn("Could not open URL.", "error", err)
						}
						_, _ = bufio.NewReader(os.Stdin).ReadBytes('\n')
						continue
					}

					slog.Warn("Could not determine whether GitHub app is installed. Continuing anyway.", "error", err)
				}
				break
			}

			var errs []error
			if gmailOAuthToken {
				errs = append(errs, errors.Join(err, client.createSecret(ctx, repo, gmailOAuthTokenSecretName, createGmailOAuthToken, force)))
			}
			if githubRefreshToken {
				createGithubRefreshToken := func(context.Context) (string, error) {
					tok, err := src.Token()
					if err != nil {
						return "", err
					}
					return tok.RefreshToken, nil
				}
				err := client.createSecret(ctx, repo, githubRefreshTokenSecretName, createGithubRefreshToken, force)
				errs = append(errs, err)
				if err == nil {
					// Unlike Gmail, GitHub OAuth tokens can't be shared. Once the GitHub
					// token is refreshed externally, it's no longer valid here.
					if err := tokenStore.Clear(); err != nil {
						slog.Warn("Unable to clear GitHub secret from keyring.", "error", err)
					}
				}
			}
			return errors.Join(errs...)
		},
	}

	gmailOAuthToken              bool
	gmailOAuthTokenSecretName    string
	githubRefreshToken           bool
	githubRefreshTokenSecretName string
	force                        bool
)

type repo struct {
	owner, repo string
}

func (r repo) String() string {
	return r.owner + "/" + r.repo
}

func parseGitHubURL(s string) (repo, error) {
	u, err := url.Parse(s)
	if err != nil {
		return repo{}, fmt.Errorf("could not parse GitHub URL: %w", err)
	}

	if !strings.EqualFold(u.Hostname(), "github.com") {
		return repo{}, fmt.Errorf("URL does not appear to be a GitHub URL")
	}

	path := u.EscapedPath()
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "/")
	parts := strings.SplitN(path, "/", 3)
	if len(parts) < 2 {
		return repo{}, fmt.Errorf("GitHub URL doesn't appear to identify a repo")
	}

	var ret repo
	ret.owner, err = url.PathUnescape(parts[0])
	if err != nil {
		return repo{}, fmt.Errorf("GitHub URL invalid: %w", err)
	}
	ret.repo, err = url.PathUnescape(parts[1])
	if err != nil {
		return repo{}, fmt.Errorf("GitHub URL invalid: %w", err)
	}

	return ret, nil
}

type githubClient struct {
	client *github.Client

	publicKeys map[repo]*github.PublicKey
}

func (c *githubClient) createSecret(ctx context.Context, repo repo, secretName string, secretValue func(context.Context) (string, error), overwriteExisting bool) error {
	if !overwriteExisting {
		secret, resp, err := c.client.Actions.GetRepoSecret(ctx, repo.owner, repo.repo, secretName)
		if err != nil {
			if resp.StatusCode != 404 {
				return fmt.Errorf("could not look up existing secret %q: %w", secretName, err)
			}
		}
		if secret != nil {
			return fmt.Errorf("cannot overwrite secret %q without --force", secretName)
		}
	}

	pk, err := c.fetchPublicKey(ctx, repo)
	if err != nil {
		return err
	}

	var secret github.SecretRequest
	secret.KeyID = pk.GetKeyID()
	val, err := secretValue(ctx)
	if err != nil {
		return fmt.Errorf("could not get secret value for %q: %w", secretName, err)
	}
	secret.EncryptedValue, err = encrypt(pk, val)
	if err != nil {
		return fmt.Errorf("could not encrypt value for %q: %w", secretName, err)
	}
	if _, err := c.client.Actions.CreateOrUpdateRepoSecret(ctx, repo.owner, repo.repo, secretName, secret); err != nil {
		return fmt.Errorf("cannot create secret %q: %w", secretName, err)
	}

	slog.InfoContext(ctx, "Created/updated secret.", "name", secretName)
	return nil
}

func (c *githubClient) fetchPublicKey(ctx context.Context, r repo) (*github.PublicKey, error) {
	if pk, ok := c.publicKeys[r]; ok {
		return pk, nil
	}
	pk, _, err := c.client.Actions.GetRepoPublicKey(ctx, r.owner, r.repo)
	if err != nil {
		return nil, fmt.Errorf("could not fetch encryption key for repo %s/%s: %w", r.owner, r.repo, err)
	}
	if c.publicKeys == nil {
		c.publicKeys = make(map[repo]*github.PublicKey)
	}
	c.publicKeys[r] = pk
	return pk, nil
}

func encrypt(pk *github.PublicKey, val string) (string, error) {
	rawKey, err := base64.StdEncoding.DecodeString(pk.GetKey())
	if err != nil {
		return "", fmt.Errorf("decode public key: %w", err)
	}
	if len(rawKey) != 32 {
		return "", fmt.Errorf("invalid public key length: %d", len(rawKey))
	}

	var key [32]byte
	copy(key[:], rawKey)

	sealed, err := box.SealAnonymous(nil, []byte(val), &key, rand.Reader)
	if err != nil {
		return "", fmt.Errorf("seal secret: %w", err)
	}

	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (c *githubClient) checkAppInstalled(ctx context.Context, target repo) error {
	for inst, err := range c.client.Apps.ListUserInstallationsIter(ctx, &github.ListOptions{PerPage: 100}) {
		if err != nil {
			return fmt.Errorf("ListUserInstallations: %w", err)
		}

		if inst.GetAppID() != inboxAtHomeAppID || !strings.EqualFold(inst.GetAppSlug(), inboxAtHomeSlug) {
			continue
		}

		for repo, err := range c.client.Apps.ListUserReposIter(ctx, inst.GetID(), &github.ListOptions{PerPage: 100}) {
			if err != nil {
				return fmt.Errorf("ListUserRepos: %w", err)
			}

			if strings.EqualFold(repo.GetFullName(), target.String()) {
				return nil
			}
		}
	}

	return fmt.Errorf("%s: %w", target, errAppNotInstalled)
}

var errAppNotInstalled = errors.New("inbox-at-home app not installed")

func createGmailOAuthToken(ctx context.Context) (string, error) {
	src := gmailTokenSource(ctx, cfg)
	tok, err := src.Token()
	if err != nil {
		return "", err
	}
	return oauth.Serialize(&oauth.Token{ClientID: cfg.ClientID, Token: tok})
}

func init() {
	authorizeGitHub.Flags().BoolVar(&gmailOAuthToken, "gmail-oauth-token", true, "Create the GitHub secret for the Gmail OAuth token.")
	authorizeGitHub.Flags().StringVar(&gmailOAuthTokenSecretName, "gmail-oauth-token-secret-name", "GMAIL_OAUTH_TOKEN", "The name for the OAuth token secret.")
	authorizeGitHub.Flags().BoolVar(&githubRefreshToken, "github-refresh-token", true, "Create the GitHub secret for the GitHub refresh token for secret management.")
	authorizeGitHub.Flags().StringVar(&githubRefreshTokenSecretName, "github-refresh-token-secret-name", "GH_REFRESH_TOKEN", "The name for the GitHub refresh token secret.")
	authorizeGitHub.Flags().BoolVar(&force, "force", false, "Overwrite the value of any existing secrets.")

	rootCmd.AddCommand(authorizeGitHub)
}
