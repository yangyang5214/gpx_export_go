package garmin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"sort"
	"strings"
	"time"
)

const userAgentAPI = "GCM-iOS-5.7.2.1"

type Client struct {
	httpClient *http.Client
	domain     string
	oauth1     *OAuth1Token
	oauth2     *OAuth2Token
}

// NewClient creates a client for the given Garmin SSO/API domain (e.g. "garmin.com" or "garmin.cn").
func NewClient(domain string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		domain:     domain,
	}
}

// WithHTTPClient sets a custom [http.Client] (timeouts, transport, etc.).
func (c *Client) WithHTTPClient(hc *http.Client) *Client {
	if hc != nil {
		c.httpClient = hc
	}
	return c
}

func (c *Client) Domain() string {
	return c.domain
}

func (c *Client) SetTokens(oauth1 *OAuth1Token, oauth2 *OAuth2Token) {
	c.oauth1 = oauth1
	c.oauth2 = oauth2
}

func (c *Client) Load(dirPath string) error {
	oauth1, oauth2, err := LoadTokens(dirPath)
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
	return SaveTokens(dirPath, c.oauth1, c.oauth2)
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

// Download performs an authenticated GET to connectapi.<domain> + path and returns the response body.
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

// UploadFIT posts a FIT activity file to Garmin Connect (/upload-service/upload).
func (c *Client) UploadFIT(fitData []byte, filename string) error {
	if filename == "" {
		filename = "upload.fit"
	}
	if c.oauth2 != nil && c.oauth2.Expired() {
		if err := c.RefreshOAuth2(); err != nil {
			return err
		}
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return err
	}
	if _, err := part.Write(fitData); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	fullURL := fmt.Sprintf("https://connectapi.%s/upload-service/upload", c.domain)
	req, err := http.NewRequest("POST", fullURL, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("User-Agent", userAgentAPI)
	if c.oauth2 != nil {
		req.Header.Set("Authorization", c.oauth2.String())
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upload FIT failed: http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func parseActivityStartTime(item map[string]any) time.Time {
	s, _ := item["startTimeLocal"].(string)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.0",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05.000",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

// GetActivityIDList returns activity IDs sorted newest-first (descending by start time).
// If maxResults > 0, only the first maxResults activities after sorting are returned
// (and pagination may stop early when enough rows are collected).
func (c *Client) GetActivityIDList(year int, activityType ActivityType, maxResults int) ([]string, error) {
	var activities []map[string]any
	start := 0
	pageLimit := 20

	for {
		params := map[string]string{
			"start": fmt.Sprintf("%d", start),
			"limit": fmt.Sprintf("%d", pageLimit),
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
			if maxResults > 0 && len(activities) >= maxResults {
				done = true
				break
			}
		}
		if done {
			break
		}
		start += pageLimit
	}

	sort.SliceStable(activities, func(i, j int) bool {
		ti, tj := parseActivityStartTime(activities[i]), parseActivityStartTime(activities[j])
		if !ti.Equal(tj) {
			if ti.IsZero() {
				return false
			}
			if tj.IsZero() {
				return true
			}
			return ti.After(tj)
		}
		idi, _ := activities[i]["activityId"].(float64)
		idj, _ := activities[j]["activityId"].(float64)
		return idi > idj
	})

	if maxResults > 0 && len(activities) > maxResults {
		activities = activities[:maxResults]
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
