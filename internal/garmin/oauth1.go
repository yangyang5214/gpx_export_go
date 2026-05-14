package garmin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yangyang5214/gpx-export-go/internal/storage"
	"github.com/dghubble/oauth1"
)

var oauthConsumer struct {
	ConsumerKey    string `json:"consumer_key"`
	ConsumerSecret string `json:"consumer_secret"`
}

func fetchOAuthConsumer() error {
	if oauthConsumer.ConsumerKey != "" {
		return nil
	}

	resp, err := http.Get("https://thegarth.s3.amazonaws.com/oauth_consumer.json")
	if err != nil {
		return &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, &oauthConsumer)
}

func getOAuth1Token(ticket, domain string) (*storage.OAuth1Token, error) {
	if err := fetchOAuthConsumer(); err != nil {
		return nil, err
	}

	config := oauth1.NewConfig(oauthConsumer.ConsumerKey, oauthConsumer.ConsumerSecret)
	token := oauth1.NewToken("", "")

	loginURL := fmt.Sprintf("https://sso.%s/sso/embed", domain)
	baseURL := fmt.Sprintf("https://connectapi.%s/oauth-service/oauth/", domain)
	reqURL := fmt.Sprintf("%spreauthorized?ticket=%s&login-url=%s&accepts-mfa-tokens=true",
		baseURL, url.QueryEscape(ticket), url.QueryEscape(loginURL))

	ctx := context.Background()
	httpClient := config.Client(ctx, token)
	httpClient.Timeout = 10 * time.Second

	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "com.garmin.android.apps.connectmobile")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &GarminConnectHttpError{Status: resp.StatusCode}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, err
	}

	oauthToken := values.Get("oauth_token")
	if oauthToken == "" {
		return nil, &GarminConnectAuthenticationError{Msg: "no oauth_token in response"}
	}

	return &storage.OAuth1Token{
		OAuthToken:       oauthToken,
		OAuthTokenSecret: values.Get("oauth_token_secret"),
		Domain:           domain,
	}, nil
}

func exchangeOAuth2(oauth1Token *storage.OAuth1Token) (*storage.OAuth2Token, error) {
	if err := fetchOAuthConsumer(); err != nil {
		return nil, err
	}

	config := oauth1.NewConfig(oauthConsumer.ConsumerKey, oauthConsumer.ConsumerSecret)
	token := oauth1.NewToken(oauth1Token.OAuthToken, oauth1Token.OAuthTokenSecret)

	baseURL := fmt.Sprintf("https://connectapi.%s/oauth-service/oauth/", oauth1Token.Domain)
	reqURL := baseURL + "exchange/user/2.0"

	ctx := context.Background()
	httpClient := config.Client(ctx, token)
	httpClient.Timeout = 10 * time.Second

	formData := url.Values{}
	if oauth1Token.MFAToken != "" {
		formData.Set("mfa_token", oauth1Token.MFAToken)
	}

	var bodyReader io.Reader
	if len(formData) > 0 {
		bodyReader = strings.NewReader(formData.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, "POST", reqURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "com.garmin.android.apps.connectmobile")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &GarminConnectHttpError{Status: resp.StatusCode}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	if expiresIn, ok := raw["expires_in"].(float64); ok {
		raw["expires_at"] = now + int64(expiresIn)
	}
	if refreshExpiresIn, ok := raw["refresh_token_expires_in"].(float64); ok {
		raw["refresh_token_expires_at"] = now + int64(refreshExpiresIn)
	}

	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}

	oauth2 := &storage.OAuth2Token{}
	if err := json.Unmarshal(data, oauth2); err != nil {
		return nil, err
	}

	return oauth2, nil
}
