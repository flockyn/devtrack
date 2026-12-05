package gdrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/oauth2"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
)

// Endpoints are the Google sign-in and Drive API addresses.
type Endpoints struct {
	AuthURL  string
	TokenURL string
	BaseURL  string // the Drive API, without /drive/v3
}

// Google holds the real endpoints; tests point it at a fake.
var Google = Endpoints{
	AuthURL:  "https://accounts.google.com/o/oauth2/auth",
	TokenURL: "https://oauth2.googleapis.com/token",
	BaseURL:  "https://www.googleapis.com",
}

// Scope lets DevTrack see and change only the files it made.
const Scope = "https://www.googleapis.com/auth/drive.file"

// tokenFile holds the refresh token, in the state dir.
const tokenFile = "gdrive-token.json"

func tokenPath(state string) string { return filepath.Join(state, tokenFile) }

// oauthConfig makes the OAuth client of the gdrive section s.
func oauthConfig(s config.Section) (*oauth2.Config, error) {
	secret, err := s.Secret("client_secret").Resolve()
	if err != nil {
		return nil, fmt.Errorf("gdrive client_secret: %w", err)
	}
	return &oauth2.Config{
		ClientID:     s.String("client_id"),
		ClientSecret: secret,
		Endpoint:     oauth2.Endpoint{AuthURL: Google.AuthURL, TokenURL: Google.TokenURL},
		Scopes:       []string{Scope},
	}, nil
}

// Authorize signs in with the OAuth client of the gdrive section s: it gives
// open the consent page URL, waits for the redirect to a loopback address and
// stores the refresh token in the state dir, readable only by the user.
func Authorize(ctx context.Context, s config.Section, open func(url string) error) error {
	conf, err := oauthConfig(s)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	conf.RedirectURL = "http://" + ln.Addr().String()
	verifier, state := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	codes := make(chan callback, 1)
	srv := &http.Server{Handler: callbackHandler(state, codes), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	authURL := conf.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce, oauth2.S256ChallengeOption(verifier))
	if err := open(authURL); err != nil {
		return err
	}
	var cb callback
	select {
	case cb = <-codes:
	case <-ctx.Done():
		return ctx.Err()
	}
	if cb.err != nil {
		return cb.err
	}
	tok, err := conf.Exchange(ctx, cb.code, oauth2.VerifierOption(verifier))
	if err != nil {
		return fmt.Errorf("gdrive sign-in: %w", err)
	}
	if tok.RefreshToken == "" {
		return errors.New("gdrive sign-in: Google sent no refresh token")
	}
	return saveToken(tok.RefreshToken)
}

// callback is the result of the redirect back from the consent page.
type callback struct {
	code string
	err  error
}

// callbackHandler takes the first redirect that carries state and sends its
// code, or its error, to codes.
func callbackHandler(state string, codes chan<- callback) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "Unexpected sign-in request.", http.StatusBadRequest)
			return
		}
		cb := callback{code: q.Get("code")}
		if e := q.Get("error"); e != "" || cb.code == "" {
			cb.err = fmt.Errorf("gdrive sign-in refused: %s", e)
			_, _ = fmt.Fprintln(w, "DevTrack was not signed in to Google Drive. You can close this tab.")
		} else {
			_, _ = fmt.Fprintln(w, "DevTrack is signed in to Google Drive. You can close this tab.")
		}
		select {
		case codes <- cb:
		default:
		}
	})
}

// saveToken writes the refresh token to the state dir, owner-only.
func saveToken(refresh string) error {
	paths, err := platform.DefaultPaths()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(paths.State, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(map[string]string{"refresh_token": refresh})
	if err != nil {
		return err
	}
	path := tokenPath(paths.State)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return err
	}
	return platform.FixPrivateFile(path)
}
