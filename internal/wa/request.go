package wa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type RequestOptions struct {
	Proxy     string
	Endpoint  string
	Timeout   time.Duration
	UserAgent string
}

var ErrProxyNotJSON = errors.New("response is not JSON")

// RequestCode performs GET /v2/code with the given params through proxy.
func RequestCode(ctx context.Context, params map[string]string, opts RequestOptions) (map[string]any, error) {
	endpoint := opts.Endpoint
	if endpoint == "" {
		endpoint = DefaultRegistrationEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid endpoint: %w", err)
	}
	query := url.Values{}
	for k, v := range params {
		query.Set(k, v)
	}
	u.RawQuery = query.Encode()

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	transport := &http.Transport{
		Proxy:               nil,
		DisableKeepAlives:   true,
		ForceAttemptHTTP2:   false,
		TLSHandshakeTimeout: timeout,
	}
	if opts.Proxy != "" {
		proxyURL, err := url.Parse(opts.Proxy)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy: %w", err)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}

	client := &http.Client{Transport: transport, Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = fmt.Sprintf("WhatsApp/%s iOS/17.6.1 Device/Apple-iPhone_15", DefaultWAVersion)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/json")

	resp, err := client.Do(req)
	if err != nil {
		// Drop the *url.Error wrapper: it embeds the full query (authkey,
		// token) and pushes the actual cause (e.g. Forbidden, timeout) past
		// log truncation.
		var ue *url.Error
		if errors.As(err, &ue) && ue.Err != nil {
			return nil, fmt.Errorf("request failed: %w", ue.Err)
		}
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	text := strings.TrimSpace(string(body))
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var data map[string]any
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("%w (http %d): %q", ErrProxyNotJSON, resp.StatusCode, truncate(text, 160))
	}
	if data == nil {
		return nil, fmt.Errorf("%w (http %d)", ErrProxyNotJSON, resp.StatusCode)
	}
	return data, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
