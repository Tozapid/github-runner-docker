package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
)

// DeviceCode is shown to the user, who enters it on VerificationURI.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// DeviceFlow signs in without a client secret or a local web server.
type DeviceFlow struct {
	ClientID string
	BaseURL  string // https://github.com if empty
}

func (d DeviceFlow) post(ctx context.Context, path string, form url.Values, out any) error {
	base := d.BaseURL
	if base == "" {
		base = "https://github.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", forge.UserAgent)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return i18n.Errorf("GitHub returned %s, check the Client ID", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (d DeviceFlow) Start(ctx context.Context, scopes string) (DeviceCode, error) {
	var out struct {
		DeviceCode
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	err := d.post(ctx, "/login/device/code", url.Values{"client_id": {d.ClientID}, "scope": {scopes}}, &out)
	if err == nil && out.Error != "" {
		err = errors.New(out.Description)
	}
	return out.DeviceCode, err
}

// Wait polls until the user confirms the code, refuses, or the code expires.
func (d DeviceFlow) Wait(ctx context.Context, code DeviceCode) (string, error) {
	interval := time.Duration(code.Interval) * time.Second
	ctx, cancel := context.WithTimeout(ctx, time.Duration(code.ExpiresIn)*time.Second)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "", errors.New(i18n.T("the sign-in code has expired"))
			}
			return "", ctx.Err()
		case <-time.After(interval):
		}
		var out struct {
			Token       string `json:"access_token"`
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		err := d.post(ctx, "/login/oauth/access_token", url.Values{
			"client_id":   {d.ClientID},
			"device_code": {code.DeviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		}, &out)
		if err != nil {
			return "", err
		}
		switch out.Error {
		case "":
			if out.Token == "" {
				return "", errors.New(i18n.T("GitHub did not return a token"))
			}
			return out.Token, nil
		case "authorization_pending":
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return "", errors.New(i18n.T("sign-in was denied"))
		default:
			return "", errors.New(out.Description)
		}
	}
}
