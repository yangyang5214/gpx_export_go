package garmin

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"

	"github.com/yangyang5214/gpx-export-go/internal/storage"
)

const userAgentSSO = "com.garmin.android.apps.connectmobile"

var (
	csrfRE    = regexp.MustCompile(`name="_csrf"\s+value="(.+?)"`)
	titleRE   = regexp.MustCompile(`<title>(.+?)</title>`)
	ticketRE  = regexp.MustCompile(`embed\?ticket=([^"]+)"`)
)

type PromptMFA func() string

func Login(email, password, domain string, promptMFA PromptMFA) (*storage.OAuth1Token, *storage.OAuth2Token, error) {
	jar, _ := cookiejar.New(nil)
	httpClient := &http.Client{Jar: jar}

	sso := fmt.Sprintf("https://sso.%s/sso", domain)
	ssoEmbed := fmt.Sprintf("%s/embed", sso)

	embedParams := url.Values{
		"id":          {"gauth-widget"},
		"embedWidget": {"true"},
		"gauthHost":   {sso},
	}

	signinParams := url.Values{
		"id":                              {"gauth-widget"},
		"embedWidget":                     {"true"},
		"gauthHost":                       {ssoEmbed},
		"service":                         {ssoEmbed},
		"source":                          {ssoEmbed},
		"redirectAfterAccountLoginUrl":    {ssoEmbed},
		"redirectAfterAccountCreationUrl": {ssoEmbed},
	}

	// Step 1: Set cookies via /sso/embed
	if _, err := doGet(httpClient, sso+"/embed", embedParams, ""); err != nil {
		return nil, nil, err
	}

	// Step 2: Get CSRF token from /sso/signin
	lastResp, err := doGet(httpClient, sso+"/signin", signinParams, ssoEmbed)
	if err != nil {
		return nil, nil, err
	}
	csrfToken := extractCSRF(lastResp)
	if csrfToken == "" {
		return nil, nil, &GarminConnectAuthenticationError{Msg: "could not find CSRF token"}
	}

	// Step 3: Submit login form
	formData := url.Values{
		"username": {email},
		"password": {password},
		"embed":    {"true"},
		"_csrf":    {csrfToken},
	}
	lastResp, err = doPost(httpClient, sso+"/signin", signinParams, ssoEmbed, formData)
	if err != nil {
		return nil, nil, err
	}

	title := extractTitle(lastResp)

	// Step 4: Handle MFA
	if strings.Contains(title, "MFA") {
		if promptMFA == nil {
			return nil, nil, &GarminConnectAuthenticationError{Msg: "MFA required but no prompt provided"}
		}
		mfaCode := promptMFA()
		csrfToken = extractCSRF(lastResp)
		mfaData := url.Values{
			"mfa-code": {mfaCode},
			"embed":    {"true"},
			"_csrf":    {csrfToken},
			"fromPage": {"setupEnterMfaCode"},
		}
		lastResp, err = doPost(httpClient, sso+"/verifyMFA/loginEnterMfaCode", signinParams, ssoEmbed, mfaData)
		if err != nil {
			return nil, nil, err
		}
		title = extractTitle(lastResp)
	}

	if title != "Success" {
		return nil, nil, &GarminConnectAuthenticationError{Msg: fmt.Sprintf("unexpected title: %s", title)}
	}

	return completeLogin(lastResp, domain)
}

func completeLogin(respBody string, domain string) (*storage.OAuth1Token, *storage.OAuth2Token, error) {
	m := ticketRE.FindStringSubmatch(respBody)
	if m == nil {
		return nil, nil, &GarminConnectAuthenticationError{Msg: "could not find ticket in response"}
	}
	ticket := m[1]

	oauth1, err := getOAuth1Token(ticket, domain)
	if err != nil {
		return nil, nil, err
	}

	oauth2, err := exchangeOAuth2(oauth1)
	if err != nil {
		return nil, nil, err
	}

	return oauth1, oauth2, nil
}

func doGet(httpClient *http.Client, urlStr string, params url.Values, referer string) (string, error) {
	reqURL := urlStr
	if len(params) > 0 {
		reqURL += "?" + params.Encode()
	}

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgentSSO)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	bodyStr := string(body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return bodyStr, &GarminConnectHttpError{Status: resp.StatusCode}
	}

	return bodyStr, nil
}

func doPost(httpClient *http.Client, urlStr string, params url.Values, referer string, formData url.Values) (string, error) {
	fullURL := urlStr
	if len(params) > 0 {
		fullURL += "?" + params.Encode()
	}

	req, err := http.NewRequest("POST", fullURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgentSSO)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", &GarminConnectConnectionError{Err: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	bodyStr := string(body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return bodyStr, &GarminConnectHttpError{Status: resp.StatusCode}
	}

	return bodyStr, nil
}

func extractCSRF(html string) string {
	m := csrfRE.FindStringSubmatch(html)
	if m == nil {
		return ""
	}
	return m[1]
}

func extractTitle(html string) string {
	m := titleRE.FindStringSubmatch(html)
	if m == nil {
		return ""
	}
	return m[1]
}
