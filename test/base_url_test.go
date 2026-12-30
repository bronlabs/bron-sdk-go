package test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/bronlabs/bron-sdk-go/sdk"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBaseURL(t *testing.T) {
	cases := []struct{ name, baseURL, wantREST, wantWS string }{
		{"unset", "", "https://api.bron.org/", "api.bron.org:443"},
		{"blank", " \n", "https://api.bron.org/", "api.bron.org:443"},
		{"explicit", "https://api.example.com", "https://api.example.com/", "api.example.com:443"},
		{"padded", " https://api.example.com\n", "https://api.example.com/", "api.example.com:443"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tunnels := make(chan string, 1)
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				tunnels <- r.Method + " " + r.Host
				w.WriteHeader(http.StatusBadGateway)
			}))
			defer proxy.Close()

			var gotREST string
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				gotREST = r.URL.String()
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})

			client := sdk.NewBronClientWithOptions(sdk.BronClientConfig{
				APIKey:      genMockJwk(),
				WorkspaceID: "wexample",
				BaseURL:     c.baseURL,
				Proxy:       proxy.URL,
			}, sdk.WithNetHTTPClient(&http.Client{Transport: transport}))

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			if _, err := client.Accounts.GetAccounts(ctx); err != nil {
				t.Fatalf("GetAccounts: %v", err)
			}
			if !strings.HasPrefix(gotREST, c.wantREST) {
				t.Errorf("REST request went to %q, want prefix %q", gotREST, c.wantREST)
			}

			if stream, err := client.Transactions.Subscribe(ctx, nil); err == nil {
				stream.Close()
				t.Fatal("Subscribe succeeded through a proxy that refuses every tunnel")
			}
			select {
			case got := <-tunnels:
				if want := "CONNECT " + c.wantWS; got != want {
					t.Errorf("WebSocket dialed %q, want %q", got, want)
				}
			default:
				t.Error("Subscribe did not dial the API")
			}
		})
	}
}
