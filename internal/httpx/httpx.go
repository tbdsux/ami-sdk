// Package httpx is the JSON-over-HTTP helper every provider shares.
package httpx

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	neturl "net/url"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
)

// maxBody caps a response read so a runaway page can't exhaust memory.
const maxBody = 64 << 20

// Client sends authenticated JSON requests for one provider.
type Client struct {
	Provider string
	HTTP     *http.Client
	Header   http.Header // auth and any fixed headers
}

// New builds a Client from cfg with the given fixed headers.
func New(provider string, cfg ami.Config, header http.Header) *Client {
	return &Client{Provider: provider, HTTP: cmp.Or(cfg.HTTPClient, http.DefaultClient), Header: header}
}

// Do sends in as JSON (nil means no body), decodes the response into out
// (nil skips decoding) and returns the raw body. Non-2xx becomes *ami.APIError.
func (c *Client) Do(ctx context.Context, method, url string, extra http.Header, in, out any) (json.RawMessage, error) {
	raw, _, err := c.DoHeader(ctx, method, url, extra, in, out)
	return raw, err
}

// DoHeader is Do that also returns the response headers.
func (c *Client) DoHeader(
	ctx context.Context, method, url string, extra http.Header, in, out any,
) (json.RawMessage, http.Header, error) {
	resp, err := c.send(ctx, method, url, "application/json", extra, in)
	if err != nil {
		return nil, nil, err
	}

	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: read response: %w", c.Provider, err)
	}

	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, nil, fmt.Errorf("%s: decode response: %w", c.Provider, err)
		}
	}

	return raw, resp.Header, nil
}

// send sends in as JSON and returns the open response. Non-2xx becomes
// *ami.APIError, with the body read and closed. extra overrides accept.
func (c *Client) send(
	ctx context.Context, method, url, accept string, extra http.Header, in any,
) (*http.Response, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, fmt.Errorf("%s: encode request: %w", c.Provider, err)
		}

		body = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.Provider, redact(err))
	}

	req.Header.Set("Accept", accept)

	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	maps.Copy(req.Header, c.Header)
	maps.Copy(req.Header, extra)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.Provider, redact(err))
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
		return nil, &ami.APIError{Provider: c.Provider, StatusCode: resp.StatusCode, Body: string(raw)}
	}

	return resp, nil
}

// redact drops the query from a *url.Error so API keys sent as query params never reach logs.
func redact(err error) error {
	var ue *neturl.Error
	if errors.As(err, &ue) {
		ue.URL, _, _ = strings.Cut(ue.URL, "?")
	}

	return err
}

// Opts unwraps a provider's Options value: nil, T or *T. Anything else is an error.
func Opts[T any](provider string, o any) (*T, error) {
	switch v := o.(type) {
	case nil:
		return nil, nil
	case *T:
		return v, nil
	case T:
		return &v, nil
	}

	return nil, fmt.Errorf("%s: Options must be *%T, got %T", provider, *new(T), o)
}

// Text returns a JSON string unquoted, any other JSON value as-is, and "" for null or absent.
func Text(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return string(raw)
	}

	return s
}

// Failed reports a per-URL failure inside an otherwise successful response.
func Failed(provider, url, reason string) error {
	return fmt.Errorf("%s: scrape %s: %s", provider, url, reason)
}

// H builds a header from key/value pairs.
func H(kv ...string) http.Header {
	h := http.Header{}
	for i := 0; i+1 < len(kv); i += 2 {
		h.Set(kv[i], kv[i+1])
	}

	return h
}
