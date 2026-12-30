package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	urlpkg "net/url"
	"strings"
	"time"

	"math"
	"math/rand"
	"strconv"

	"github.com/bronlabs/bron-sdk-go/sdk/auth"
)

type RequestOptions struct {
	Method string
	Path   string
	Body   interface{}
	Query  interface{}
}

// APIError is returned for non-2xx responses
type APIError struct {
	Status    int
	Code      string
	Message   string
	RequestID string
	Embedded  map[string]any
	// RetryAfter is how long the server asked to wait, 0 if it did not say.
	RetryAfter time.Duration
}

func (e *APIError) Error() string { return e.Message }

type RetryPolicy struct {
	Max  int
	Base time.Duration
}

type Client struct {
	httpClient *http.Client
	baseURL    string
	apiKey     string
	signer     func(auth.BronJwtOptions) (string, error)
	clock      func() time.Time
	retry      *RetryPolicy
}

func NewClient(baseURL, apiKey string) *Client {
	return NewClientWithHTTP(baseURL, apiKey, &http.Client{Timeout: 30 * time.Second})
}

// ProxyFunc routes through proxyURL (scheme://[user:pass@]host:port). An empty
// URL falls back to the HTTP_PROXY / HTTPS_PROXY env vars, a malformed one fails
// every request.
func ProxyFunc(proxyURL string) func(*http.Request) (*urlpkg.URL, error) {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return http.ProxyFromEnvironment
	}

	u, err := urlpkg.Parse(proxyURL)
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return func(*http.Request) (*urlpkg.URL, error) { return nil, ErrInvalidProxy }
	}
	return http.ProxyURL(u)
}

// ErrInvalidProxy leaves the URL out: it can contain a password.
var ErrInvalidProxy = errors.New("invalid proxy URL, want scheme://[user:pass@]host:port")

func NewClientWithHTTP(baseURL, apiKey string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		httpClient: hc,
		baseURL:    baseURL,
		apiKey:     apiKey,
		signer:     auth.GenerateBronJwt,
		clock:      time.Now,
	}
}

func (c *Client) SetSigner(s func(auth.BronJwtOptions) (string, error)) {
	if s != nil {
		c.signer = s
	}
}

func (c *Client) SetClock(cl func() time.Time) {
	if cl != nil {
		c.clock = cl
	}
}

func (c *Client) SetRetryPolicy(p RetryPolicy) { c.retry = &p }

func (c *Client) Request(result interface{}, options RequestOptions) error {
	return c.RequestWithContext(context.Background(), result, options)
}

func (c *Client) RequestWithContext(ctx context.Context, result interface{}, options RequestOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	pathWithQuery := options.Path
	url := c.baseURL + pathWithQuery
	if options.Query != nil {
		queryBytes, _ := json.Marshal(options.Query)
		var qMap map[string]interface{}
		json.Unmarshal(queryBytes, &qMap)
		if len(qMap) > 0 {
			params := urlpkg.Values{}
			for k, v := range qMap {
				if v == nil {
					continue
				}
				switch val := v.(type) {
				case []interface{}:
					strVals := make([]string, len(val))
					for i, e := range val {
						strVals[i] = fmt.Sprintf("%v", e)
					}
					params.Set(k, strings.Join(strVals, ","))
				default:
					params.Set(k, fmt.Sprintf("%v", val))
				}
			}
			if qs := params.Encode(); qs != "" {
				pathWithQuery += "?" + params.Encode()
				url += "?" + qs
			}
		}
	}

	var bodyBytes []byte
	if options.Body != nil {
		jb, err := json.Marshal(options.Body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyBytes = jb
	}

	attempt := 0
	for {
		var body io.Reader
		if bodyBytes != nil {
			body = bytes.NewBuffer(append([]byte(nil), bodyBytes...))
		}

		req, err := http.NewRequestWithContext(ctx, options.Method, url, body)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		bodyStr := ""
		if bodyBytes != nil {
			bodyStr = string(bodyBytes)
		}
		var jwk map[string]interface{}
		json.Unmarshal([]byte(c.apiKey), &jwk)
		kid, _ := jwk["kid"].(string)
		issuedAt := c.clock().Unix()
		token, err := c.signer(auth.BronJwtOptions{Method: options.Method, Path: pathWithQuery, Body: bodyStr, Kid: kid, PrivateKey: c.apiKey, Iat: &issuedAt})
		if err != nil {
			return fmt.Errorf("failed to generate JWT: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "ApiKey "+token)
		req.Header.Set("User-Agent", "Bron SDK Go/"+SDK_VERSION)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			// network error: retry only if policy allows and method idempotent
			if c.shouldRetry(options.Method, 0) && attempt < c.maxAttempts() {
				if waitErr := c.sleepBackoff(ctx, attempt, 0); waitErr == nil {
					attempt++
					continue
				}
			}
			return fmt.Errorf("failed to execute request: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			retryAfter := ParseRetryAfter(resp.Header.Get("Retry-After"))

			if Retryable(resp.StatusCode, retryAfter) && c.shouldRetry(options.Method, resp.StatusCode) && attempt < c.maxAttempts() {
				var waitErr error
				if retryAfter > 0 {
					waitErr = c.sleepCtx(ctx, retryAfter)
				} else {
					waitErr = c.sleepBackoff(ctx, attempt, resp.StatusCode)
				}
				if waitErr == nil {
					attempt++
					continue
				}
			}
			b, _ := io.ReadAll(resp.Body)
			return NewAPIError(resp.StatusCode, resp.Header, b)
		}

		if result != nil {
			if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
				return fmt.Errorf("failed to decode response: %w", err)
			}
		}
		return nil
	}
}

func (c *Client) maxAttempts() int {
	if c.retry == nil || c.retry.Max <= 0 {
		return 0
	}
	return c.retry.Max
}

func (c *Client) shouldRetry(method string, status int) bool {
	// Only retry idempotent GET by default
	return strings.EqualFold(method, http.MethodGet)
}

const maxRetryAfter = time.Minute

// Retryable reports whether a request answered with status is worth repeating:
// 424 (a failure behind the API), 429 and 5xx, unless the server asks to wait
// longer than a minute.
func Retryable(status int, retryAfter time.Duration) bool {
	temporary := status == http.StatusFailedDependency || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
	return temporary && retryAfter <= maxRetryAfter
}

// ParseRetryAfter reads a Retry-After header, either seconds or an HTTP date.
// It returns 0 when the header is absent, malformed or in the past.
func ParseRetryAfter(value string) time.Duration {
	if secs, err := strconv.Atoi(value); err == nil {
		return time.Duration(min(max(secs, 0), math.MaxInt32)) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(time.Until(at), 0)
	}
	return 0
}

func (c *Client) sleepBackoff(ctx context.Context, attempt int, _ int) error {
	if c.retry == nil || c.retry.Base <= 0 {
		return nil
	}
	delay := c.retry.Base << attempt
	// jitter: +/- 50%
	j := time.Duration(rand.Int63n(int64(delay))) - delay/2
	return c.sleepCtx(ctx, delay+j)
}

func (c *Client) sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// NewAPIError reads an error answer of the API.
func NewAPIError(status int, header http.Header, body []byte) *APIError {
	// Bron public API exposes the trace id via the `Correlation-Id` response
	// header AND as `id` in the error JSON body. Common alternate header
	// spellings are checked too for cross-environment robustness.
	var reqID string
	for _, h := range []string{"Correlation-Id", "X-Correlation-ID", "X-Correlation-Id", "X-Request-ID", "X-Request-Id"} {
		if v := header.Get(h); v != "" {
			reqID = v
			break
		}
	}
	type errPayload struct {
		ID               string         `json:"id"`
		Code             string         `json:"code"`
		Message          string         `json:"message"`
		Error            string         `json:"error"`
		ErrorDescription string         `json:"error_description"`
		RequestID        string         `json:"requestId"`
		Embedded         map[string]any `json:"_embedded"`
	}
	var p errPayload
	_ = json.Unmarshal(body, &p)
	msg := p.Message
	if msg == "" {
		msg = p.Error
	}
	if msg == "" {
		msg = p.ErrorDescription
	}
	if msg == "" {
		msg = string(body)
	}
	code := p.Code
	if code == "" {
		code = p.Error
	}
	if code == "" {
		code = http.StatusText(status)
	}
	if reqID == "" {
		reqID = p.ID
	}
	if reqID == "" {
		reqID = p.RequestID
	}
	return &APIError{Status: status, Code: code, Message: msg, RequestID: reqID, Embedded: p.Embedded, RetryAfter: ParseRetryAfter(header.Get("Retry-After"))}
}
