package test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/bronlabs/bron-sdk-go/sdk"
	sdkhttp "github.com/bronlabs/bron-sdk-go/sdk/http"
)

func TestProxyAppliesToREST(t *testing.T) {
	var proxied, direct int
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "api.example.com" {
			proxied++
		}
		_, _ = w.Write([]byte(`{"accounts":[]}`))
	}))
	defer proxy.Close()

	config := sdk.BronClientConfig{APIKey: genMockJwk(), WorkspaceID: "wexample", BaseURL: "http://api.example.com", Proxy: proxy.URL}

	if _, err := sdk.NewBronClient(config).Accounts.GetAccounts(context.Background()); err != nil {
		t.Fatalf("GetAccounts: %v", err)
	}
	if proxied != 1 {
		t.Errorf("proxy saw %d requests, want 1", proxied)
	}

	own := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		direct++
		return httptest.NewRecorder().Result(), nil
	})}
	_, _ = sdk.NewBronClientWithOptions(config, sdk.WithNetHTTPClient(own)).Accounts.GetAccounts(context.Background())
	if direct != 1 || proxied != 1 {
		t.Errorf("own HTTP client: direct=%d proxied=%d, want 1 and 1", direct, proxied)
	}
}

func TestMalformedProxyIsAnError(t *testing.T) {
	var direct int
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct++ }))
	defer api.Close()

	for _, proxy := range []string{"localhost:3128", "proxy.example.com", "user:secret@proxy.example.com:3128", "http://", "http://:3128"} {
		t.Run(proxy, func(t *testing.T) {
			client := sdk.NewBronClient(sdk.BronClientConfig{APIKey: genMockJwk(), WorkspaceID: "wexample", BaseURL: api.URL, Proxy: proxy})

			_, restErr := client.Accounts.GetAccounts(context.Background())
			_, streamErr := client.Transactions.Subscribe(context.Background(), nil)

			for _, err := range []error{restErr, streamErr} {
				if !errors.Is(err, sdkhttp.ErrInvalidProxy) {
					t.Errorf("err = %v, want ErrInvalidProxy", err)
				}
				if err != nil && strings.Contains(err.Error(), "secret") {
					t.Errorf("the error shows the password: %v", err)
				}
			}
		})
	}

	if direct != 0 {
		t.Errorf("%d requests bypassed the proxy", direct)
	}
}
