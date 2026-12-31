# bron-sdk-go

Go SDK for the [Bron](https://bron.org) API. Auto-generated from the OpenAPI spec; thin layer on top — typed models, JWT signing, retries, structured errors. Looking for a CLI instead? See [`bron-cli`](https://github.com/bronlabs/bron-cli).

## Install

```bash
go get github.com/bronlabs/bron-sdk-go/sdk
```

## Authenticate

Generate a P-256 keypair, paste the **public** half into the Bron UI (API keys), pass the **private** JWK to the client.

```bash
go run github.com/bronlabs/bron-sdk-go/cmd/keygen
```

```go
client := sdk.NewBronClient(sdk.BronClientConfig{
    APIKey:      os.Getenv("BRON_API_KEY"),       // private JWK
    WorkspaceID: os.Getenv("BRON_WORKSPACE_ID"),
    BaseURL:     os.Getenv("BRON_BASE_URL"),      // optional, default https://api.bron.org
})
```

The SDK signs every request with a short-lived JWT (ES256). No token caching, no revocation flow.

## Use

```go
ctx := context.Background()

accounts, _ := client.Accounts.GetAccounts(ctx)                                            // no filters
accounts, _  = client.Accounts.GetAccounts(ctx, &types.AccountsQuery{Limit: new("50")})    // with filters

netID, asset, addr := "ETH", "5000", "0x428C..."
tx, err := client.Transactions.CreateTransaction(ctx, types.CreateTransaction{
    AccountID:       accounts.Accounts[0].AccountID,
    ExternalID:      uuid.New().String(),
    TransactionType: types.TransactionType_WITHDRAWAL,
    Params: types.WithdrawalParams{
        Amount: "0.1", AssetID: &asset, NetworkID: &netID, ToAddress: &addr,
    },
})
```

- **Resources:** `client.Accounts`, `Balances`, `Transactions`, `AddressBook`, `Assets`, `Networks`, `Symbols`, `Stakes`, `Workspaces`, …
- **Method shape:** `ctx` first; query struct is optional.
- **Returns:** `Get*`/`Create*` → `(*types.Resource, error)`; void ops → `error`.
- **Typed params per `transactionType`:** `WithdrawalParams`, `AllowanceParams`, `StakeDelegationParams`, `FiatOutParams`, … `Params` is `interface{}` — pass any struct (or `json.RawMessage`) for unsupported shapes.

## Subscribe (WebSocket)

A subscription is "GET extended": same query as the matching list endpoint,
the server replays the historical match as the first frame, then keeps the
connection open and pushes live updates as additional frames of the same
response shape (a list with one element per change in steady state).

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

stream, err := client.Transactions.Subscribe(ctx, &types.TransactionsQuery{
    TransactionStatuses: &[]types.TransactionStatus{
        types.TransactionStatus_SIGNING_REQUIRED,
        types.TransactionStatus_WAITING_APPROVAL,
    },
})
if err != nil { /* ... */ }
defer stream.Close()

for batch := range stream.Updates() {
    for _, tx := range batch.Transactions {
        log.Printf("tx %s → %s", tx.TransactionID, tx.Status)
    }
}
if err := stream.Err(); err != nil {
    log.Printf("stream ended: %v", err)
}
```

- **First frame** = historical match (same shape as `GetTransactions`).
- **Subsequent frames** = live updates, each typically a single-element list. The `IsTerminated`, `AssetIDs`, `BlockchainTxID`, `LoanID`, `IsTestnet`, `CanSignWithDeviceID` and address filters (`ToAccountID` included) do not apply to live updates: check them in your loop.
- **Skip the initial replay**: pass `Limit: new("0")`.
- **Always `defer stream.Close()`** — sends `UNSUBSCRIBE` and tears down the WebSocket. The channel closes when ctx is cancelled, `Close` is called, or on an error the stream cannot recover from (a server logout, a 4xx answer, a `Retry-After` longer than a minute); check `stream.Err()` after for the cause.
- **Proxy**: `BronClientConfig.Proxy` (or `HTTP_PROXY` / `HTTPS_PROXY` env vars) applies to both REST and WebSocket. With a malformed URL, such as `localhost:3128` without a scheme, every request and subscription returns `http.ErrInvalidProxy`. A client passed with `sdk.WithNetHTTPClient` keeps its own proxy settings for REST. Inject a custom `*websocket.Dialer` via `realtime.WithDialer` if you need TLS or NetDial overrides.

### Auto-reconnect

The transport keeps the subscription alive across server-initiated disconnects:

- **Ping every 15s** so the server's ~60s idle timeout never fires.
- **Transparent re-dial + re-SUBSCRIBE** on close 1006 / network drops / server restart, reusing the same `Correlation-Id` so log correlation stays stable.
- **Linear backoff** 1s → 2s → … → 10s on flapping or dial failures; reset to 0 once a connection has been stable for 30s.
- **424, 429 and 5xx answers** to the subscription are retried with the same backoff, or after `Retry-After` if that is up to a minute. A longer `Retry-After` or any other 4xx ends the stream.
- **Close code 4000** (logout) ends the stream permanently — `stream.Err()` returns the sentinel.
- **Close code 4001** (token refresh) reconnects with a fixed 1s delay.

After a reconnect the stream reads the transactions whose `UpdatedAt` has moved
while the connection was down and delivers them before the live updates. The
history is not replayed. Only the current state of each transaction is delivered,
not the statuses it went through in between, and an update can arrive twice around
a reconnect. If that read fails, the stream reconnects and tries again.

That read applies your filters except `AssetIDs` and `IsTerminated: false`, because a
transaction can stop matching those on its way. So a transaction that ended while the
connection was down is delivered too, if it matches the other filters.

### Observability

```go
import "log/slog"

client := sdk.NewBronClientWithOptions(cfg,
    // Structured logs to stderr, frame-level if you set Level: LevelDebug.
    sdk.WithRealtimeLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
        Level: slog.LevelDebug,
    }))),

    // Or a programmatic hook for metrics/Sentry/whatever.
    sdk.WithRealtimeLifecycleHandler(func(evt realtime.LifecycleEvent) {
        switch evt.Kind {
        case realtime.EventReconnecting:
            metrics.Inc("ws.reconnecting", "uri", evt.URI)
        case realtime.EventReconnected:
            metrics.Inc("ws.reconnected", "attempts", evt.Attempt)
        }
    }),
)
```

`LifecycleEvent` carries `CorrelationID`, `URI`, `Attempt`, `Backoff`, and
the triggering `Err`. Authorization tokens never appear in logs.

## Errors

Non-2xx responses come back as `*http.APIError` (`Status`, `Code`, `Message`, `RequestID`, `Embedded`, `RetryAfter`):

```go
var apiErr *http.APIError
if errors.As(err, &apiErr) { /* ... */ }
```

`Embedded` holds the `_embedded` object of the error body when the API sends one. A repeated create answers `409 already-exists` with the existing id in `apiErr.Embedded["transactionId"]`.

## Retries

Exponential backoff + jitter for idempotent verbs, honors `Retry-After` up to a minute; a longer one returns the error at once, with the wait in `APIError.RetryAfter`. Off by default.

```go
client := sdk.NewBronClientWithOptions(cfg,
    sdk.WithRetryPolicy(http.RetryPolicy{Max: 3, Base: 200 * time.Millisecond}),
)
```

## Advanced

Inject your own transport, signer, or clock — useful for proxies, tracing, deterministic tests:

```go
client := sdk.NewBronClientWithOptions(cfg,
    sdk.WithNetHTTPClient(&http.Client{Timeout: 10 * time.Second}),
    sdk.WithSigner(func(o auth.BronJwtOptions) (string, error) { return auth.GenerateBronJwt(o) }),
    sdk.WithClock(func() time.Time { return time.Unix(1_700_000_000, 0) }),
)
```

## Contributors

```bash
make generate    # regenerate sdk/types + sdk/api from bron-open-api-public.json
make build
make test
make publish     # bumps patch, tags, pushes (release)
```

Keep `bron-open-api-public.json` in sync with the upstream public-api before regenerating.

## License

MIT License - see LICENSE file for details.
