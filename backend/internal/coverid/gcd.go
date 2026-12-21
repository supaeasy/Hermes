package coverid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxResponse    = 8 << 20
	maxCoverPixels = 16_000_000
	// Some issues have dozens of variant covers.
	maxCovers = 12
)

// requestError is a failed request. A wait set by the server or
// a rejected login replaces the usual retry interval.
type requestError struct {
	reason string
	wait   time.Duration
}

func (e requestError) Error() string { return e.reason }

// client reads covers from the Grand Comics Database API.
type client struct {
	http     *http.Client
	base     *url.URL
	username string
	password string
}

func newClient(base, username, password string) (*client, error) {
	parsed, err := url.Parse(base)
	if err != nil {
		return nil, err
	}

	return &client{
		http: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		base: parsed, username: username, password: password,
	}, nil
}

func (c *client) get(ctx context.Context, target string, login bool) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}

	request.Header.Set("User-Agent", "Hermes (self-hosted comic server; https://github.com/supaeasy/Hermes)")

	// The API answers with a web page otherwise.
	request.Header.Set("Accept", "application/json, image/*")

	if login && c.username != "" {
		request.SetBasicAuth(c.username, c.password)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return nil, requestError{reason: "Grand Comics Database does not answer: " + err.Error()}
	}

	defer response.Body.Close()

	switch {
	case response.StatusCode == http.StatusOK:
	case response.StatusCode == http.StatusTooManyRequests:
		wait := time.Hour
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
			wait = time.Duration(seconds+1) * time.Second
		}
		return nil, requestError{"Grand Comics Database request limit reached", wait}
	case response.StatusCode == http.StatusUnauthorized:
		return nil, requestError{"Grand Comics Database rejected the login, check HERMES_GCD_USERNAME and HERMES_GCD_PASSWORD", time.Hour}
	default:
		return nil, requestError{reason: fmt.Sprintf("Grand Comics Database answered with status %d", response.StatusCode)}
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil {
		return nil, requestError{reason: "Grand Comics Database response interrupted"}
	}

	if len(data) > maxResponse {
		return nil, errors.New("response too large")
	}

	return data, nil
}

// covers returns the hashes of an issue's published covers,
// including variants.
func (c *client) covers(ctx context.Context, seriesID int64, number string) ([]hash, error) {
	target := c.base.JoinPath("api/v2/issues/")
	target.RawQuery = url.Values{
		"series": {strconv.FormatInt(seriesID, 10)},
		"number": {number},
	}.Encode()

	data, err := c.get(ctx, target.String(), true)
	if err != nil {
		return nil, err
	}

	var list struct {
		Results []struct {
			CoverURL string `json:"cover_url"`
		} `json:"results"`
	}

	if err := json.Unmarshal(data, &list); err != nil {
		return nil, requestError{reason: "Unexpected Grand Comics Database response"}
	}

	var result []hash
	var failed error

	for _, issue := range list.Results {
		if len(result) == maxCovers {
			break
		}

		if !c.trusted(issue.CoverURL) {
			continue
		}

		data, err := c.get(ctx, issue.CoverURL, false)
		if err != nil {
			// One missing scan must not block the comic.
			failed = err
			continue
		}

		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width*config.Height > maxCoverPixels {
			continue
		}

		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			result = append(result, differenceHash(img))
		}
	}

	if len(result) == 0 && failed != nil {
		return nil, failed
	}

	return result, nil
}

// trusted keeps the server from fetching arbitrary addresses.
func (c *client) trusted(target string) bool {
	parsed, err := url.Parse(target)

	return err == nil && parsed.Scheme == c.base.Scheme &&
		(parsed.Host == c.base.Host || strings.HasSuffix(parsed.Host, ".comics.org"))
}
