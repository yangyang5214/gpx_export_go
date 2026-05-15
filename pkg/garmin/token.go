package garmin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type OAuth1Token struct {
	OAuthToken             string     `json:"oauth_token"`
	OAuthTokenSecret       string     `json:"oauth_token_secret"`
	MFAToken               string     `json:"mfa_token,omitempty"`
	MFAExpirationTimestamp *time.Time `json:"mfa_expiration_timestamp,omitempty"`
	Domain                 string     `json:"domain,omitempty"`
}

type OAuth2Token struct {
	Scope                 string `json:"scope"`
	JTI                   string `json:"jti"`
	TokenType             string `json:"token_type"`
	AccessToken           string `json:"access_token"`
	RefreshToken          string `json:"refresh_token"`
	ExpiresIn             int64  `json:"expires_in"`
	ExpiresAt             int64  `json:"expires_at"`
	RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
	RefreshTokenExpiresAt int64  `json:"refresh_token_expires_at"`
}

func (t *OAuth2Token) Expired() bool {
	return t.ExpiresAt < time.Now().Unix()
}

func (t OAuth2Token) String() string {
	return fmt.Sprintf("%s %s", t.TokenType, t.AccessToken)
}

// LoadTokens reads oauth1_token.json and oauth2_token.json from dirPath (Garmin Connect export layout).
func LoadTokens(dirPath string) (*OAuth1Token, *OAuth2Token, error) {
	oauth1 := &OAuth1Token{}
	data, err := os.ReadFile(filepath.Join(dirPath, "oauth1_token.json"))
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(data, oauth1); err != nil {
		return nil, nil, err
	}

	oauth2 := &OAuth2Token{}
	data, err = os.ReadFile(filepath.Join(dirPath, "oauth2_token.json"))
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(data, oauth2); err != nil {
		return nil, nil, err
	}

	return oauth1, oauth2, nil
}

// SaveTokens writes oauth1_token.json and oauth2_token.json under dirPath.
func SaveTokens(dirPath string, oauth1 *OAuth1Token, oauth2 *OAuth2Token) error {
	if err := os.MkdirAll(dirPath, 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(oauth1, "", "    ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dirPath, "oauth1_token.json"), data, 0600); err != nil {
		return err
	}

	data, err = json.MarshalIndent(oauth2, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dirPath, "oauth2_token.json"), data, 0600)
}
