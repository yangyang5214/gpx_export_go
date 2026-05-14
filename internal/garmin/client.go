package garmin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yangyang5214/gpx-export-go/internal/storage"
)

const userAgentAPI = "GCM-iOS-5.7.2.1"

type Client struct {
	httpClient *http.Client
	domain string
	oauth1 *storage.OAuth1Token
	oauth2 *storage.OAuth2Token
}

func NewClient(domain string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		domain:     domain,
	}
}

func (c *Client) Domain() string {
	return c.domain
}

func (c *Client) SetTokens(oauth1 *storage.OAuth1Token, oauth2 *storage.OAuth2Token) {
	c.oauth1 = oauth1
	c.oauth2 = oauth2
}

func (c *Client) Load(dirPath string) error {
	oauth1, oauth2, err := storage.LoadTokens(dirPath)
	if err != nil {
		return err
	}
	c.oauth1 = oauth1
	c.oauth2 = oauth2
	c.domain = oauth1.Domain
	return nil
}

func (c *Client) Dump(dirPath string) error {
	if c.oauth1 != nil {
		c.oauth1.Domain = c.domain
	}
	return storage.SaveTokens(dirPath, c.oauth1, c.oauth2)
}

func (c *Client) RefreshOAuth2() error {
	if c.oauth1 == nil {
		return &GarminConnectAuthenticationError{Msg: "OAuth1 token required for refresh"}
	}
	oauth2, err := exchangeOAuth2(c.oauth1)
	if err != nil {
		return err
	}
	c.oauth2 = oauth2
	return nil
}

func (c *Client) ConnectAPI(path string, params map[string]string) ([]map[string]any, error) {
	if c.oauth2 != nil && c.oauth2.Expired() {
		if err := c.RefreshOAuth2(); err != nil {
			return nil, err
		}
	}

	fullURL := fmt.Sprintf("https://connectapi.%s%s", c.domain, path)
	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgentAPI)
	if c.oauth2 != nil {
		req.Header.Set("Authorization", c.oauth2.String())
	}

	q := req.URL.Query()
	for k, v := range params {
		q.Add(k, v)
	}
	req.URL.RawQuery = q.Encode()

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode == 204 {
		return nil, nil
	}

	if resp.StatusCode == 429 {
		return nil, &GarminConnectTooManyRequestsError{Status: resp.StatusCode}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &GarminConnectHttpError{Status: resp.StatusCode}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result []map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *Client) Download(path string) ([]byte, error) {
	if c.oauth2 != nil && c.oauth2.Expired() {
		if err := c.RefreshOAuth2(); err != nil {
			return nil, err
		}
	}

	fullURL := fmt.Sprintf("https://connectapi.%s%s", c.domain, path)
	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgentAPI)
	if c.oauth2 != nil {
		req.Header.Set("Authorization", c.oauth2.String())
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &GarminConnectHttpError{Status: resp.StatusCode}
	}

	return io.ReadAll(resp.Body)
}

func (c *Client) GetActivityIDList(year int, activityType ActivityType) ([]string, error) {
	var activities []map[string]any
	start := 0
	limit := 20

	for {
		params := map[string]string{
			"start": fmt.Sprintf("%d", start),
			"limit": fmt.Sprintf("%d", limit),
			"_":     fmt.Sprintf("%d", time.Now().UnixMilli()),
		}
		if activityType != "" {
			params["activityType"] = string(activityType)
		}

		act, err := c.ConnectAPI("/activitylist-service/activities/search/activities", params)
		if err != nil {
			return nil, err
		}
		if len(act) == 0 {
			break
		}

		done := false
		for _, item := range act {
			startTime, _ := item["startTimeLocal"].(string)
			if year != 0 && !strings.HasPrefix(startTime, fmt.Sprintf("%d", year)) {
				done = true
				break
			}
			activities = append(activities, item)
		}
		if done {
			break
		}
		start += limit
	}

	var ids []string
	for _, item := range activities {
		activityTypeInfo, ok := item["activityType"].(map[string]any)
		if ok && activityTypeInfo["typeKey"] == "other" {
			continue
		}
		activityID, ok := item["activityId"].(float64)
		if !ok {
			continue
		}
		ids = append(ids, strings.Split(fmt.Sprintf("%.0f", activityID), "_")[0])
	}
	return ids, nil
}
