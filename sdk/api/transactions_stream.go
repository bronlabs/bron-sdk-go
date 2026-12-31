package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	nethttp "net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bronlabs/bron-sdk-go/sdk/http"
	"github.com/bronlabs/bron-sdk-go/sdk/realtime"
	"github.com/bronlabs/bron-sdk-go/sdk/types"
)

const (
	catchUpPageSize   = 1000
	maxListInURL      = 100
	lateCommitOverlap = time.Minute
)

// Subscribe opens a WebSocket subscription that mirrors GetTransactions(query).
//
// The first frame on the returned stream is the historical match (same shape
// as GetTransactions); subsequent frames are live updates, each typically a
// single-element transactions list. To skip the initial replay (only live
// updates), pass a query with Limit set to "0". Live updates ignore part of the
// filters, IsTerminated and AssetIDs among them: check those in your loop.
//
// The stream survives dropped connections and 424, 429 or 5xx answers. After a
// reconnect it reads the transactions whose UpdatedAt has moved in between and
// delivers them before the live updates, without replaying the history. Only
// the current state of each transaction is delivered, not the statuses it went
// through while the connection was down. An update can be delivered twice
// around a reconnect.
//
// Always call stream.Close() when done — it sends UNSUBSCRIBE and tears down
// the connection. The channel closes when ctx is cancelled, Close is called, or
// on an error the stream cannot recover from: a server logout, another 4xx
// answer, or a Retry-After longer than a minute. Check stream.Err() afterwards
// to inspect the cause.
func (api *TransactionsAPI) Subscribe(ctx context.Context, query *types.TransactionsQuery) (*TransactionsStream, error) {
	return api.SubscribeWithFilter(ctx, query)
}

// SubscribeWithFilter is Subscribe for a filter that is not a
// *types.TransactionsQuery: any value that marshals to a JSON object with the
// same field names.
func (api *TransactionsAPI) SubscribeWithFilter(ctx context.Context, filter interface{}) (*TransactionsStream, error) {
	if api.realtime == nil {
		return nil, fmt.Errorf("transactions: realtime client is not configured")
	}

	query, err := filterToQuery(filter)
	if err != nil {
		return nil, fmt.Errorf("transactions: encode filter: %w", err)
	}

	liveOnly := query["limit"] == "0"

	s := &TransactionsStream{
		updates:  make(chan *types.Transactions, 16),
		api:      api,
		query:    query,
		liveOnly: liveOnly,
		seen:     map[string]seenUpdate{},
		pruneAt:  catchUpPageSize,
	}
	s.historyDone.Store(liveOnly)

	ctx, s.cancel = context.WithCancel(ctx)

	s.inner, err = api.realtime.Subscribe(ctx, realtime.Subscription{
		URI:          fmt.Sprintf("/workspaces/%s/transactions", api.workspaceID),
		Filter:       query,
		ResumeFilter: s.resumeFilter,
		OnFrame:      s.noteHistory,
	})
	if err != nil {
		s.cancel()
		return nil, err
	}

	s.startedAt = s.inner.StartedAt().Add(-time.Second).UnixMilli()
	s.cursor = s.startedAt
	go s.run(ctx)

	return s, nil
}

// TransactionsStream is a typed view over a realtime.Stream; Updates yields
// decoded *types.Transactions frames (initial match first, then live updates
// — same shape both times).
type TransactionsStream struct {
	updates  chan *types.Transactions
	inner    *realtime.Stream
	api      *TransactionsAPI
	query    map[string]interface{}
	liveOnly bool
	cancel   context.CancelFunc
	err      error

	historyDone atomic.Bool

	startedAt int64
	cursor    int64
	behind    bool
	seen      map[string]seenUpdate
	pruneAt   int
}

type seenUpdate struct {
	at     int64
	status types.TransactionStatus
}

// Updates returns the decoded frame channel. Closed when the stream ends.
func (s *TransactionsStream) Updates() <-chan *types.Transactions { return s.updates }

// Err returns the connection-ending error after Updates() is closed, or nil
// for a clean shutdown.
func (s *TransactionsStream) Err() error {
	if s.err != nil {
		return s.err
	}
	return s.inner.Err()
}

// Close sends UNSUBSCRIBE and tears down the connection. Safe to call
// multiple times.
func (s *TransactionsStream) Close() error {
	defer s.cancel()
	return s.inner.Close()
}

func (s *TransactionsStream) resumeFilter() interface{} {
	if !s.historyDone.Load() {
		return s.query
	}

	query := maps.Clone(s.query)
	query["limit"] = "0"
	return query
}

func (s *TransactionsStream) noteHistory(f realtime.Frame) {
	if s.historyDone.Load() || f.Status >= 400 {
		return
	}

	var batch struct{ Transactions []json.RawMessage }
	if err := json.Unmarshal(f.Body, &batch); err == nil && isAnswer(len(batch.Transactions)) {
		s.historyDone.Store(true)
	}
}

// isAnswer tells the answer to SUBSCRIBE from a live update, which always
// carries one transaction. One transaction can be either: the history stays due.
func isAnswer(transactions int) bool { return transactions != 1 }

func (s *TransactionsStream) run(ctx context.Context) {
	defer close(s.updates)
	defer s.cancel()

	started := s.liveOnly
	historyRead := s.liveOnly

	for f := range s.inner.Frames() {
		if f.Status >= 400 {
			header := nethttp.Header{}
			for name, value := range f.Headers {
				header.Set(name, value)
			}

			apiErr := http.NewAPIError(f.Status, header, f.Body)
			s.err = fmt.Errorf("subscribe failed (status=%d): %w", f.Status, apiErr)
			if apiErr.RetryAfter > 0 {
				s.err = fmt.Errorf("%w, retry after %s", s.err, apiErr.RetryAfter.Round(time.Second))
			}
			return
		}

		if f.Resumed && started {
			if err := s.catchUp(ctx); err != nil {
				if ctx.Err() != nil {
					return
				}

				err = fmt.Errorf("read updates missed during a reconnect: %w", err)
				if isPermanent(err) {
					s.err = err
					return
				}
				s.inner.Reconnect(err)
			}
		}

		if len(f.Body) == 0 {
			continue
		}

		var batch types.Transactions
		if err := json.Unmarshal(f.Body, &batch); err != nil {
			s.err = fmt.Errorf("decode transactions frame: %w", err)
			return
		}

		answer := isAnswer(len(batch.Transactions))
		replay := answer || f.Resumed && !historyRead
		historyRead = historyRead || answer

		if f.Resumed && started && len(batch.Transactions) == 0 {
			continue
		}
		started = true

		if !s.deliver(ctx, &batch, replay) {
			return
		}
	}
}

func (s *TransactionsStream) catchUp(ctx context.Context) error {
	s.behind = true

	from := max(s.cursor-lateCommitOverlap.Milliseconds(), s.startedAt) - 1
	if value, ok := s.query["updatedAtFrom"].(string); ok {
		if requested, err := strconv.ParseInt(value, 10, 64); err == nil {
			from = max(from, requested)
		}
	}

	newest := s.cursor
	for _, query := range splitLongLists(s.catchUpFilter()) {
		last, err := s.readUpdates(ctx, query, from)
		if err != nil {
			return err
		}
		newest = max(newest, last)
	}

	s.cursor = newest
	s.behind = false
	s.pruneAt = len(s.seen) + catchUpPageSize
	return nil
}

// catchUpFilter leaves out the filters that a transaction can stop matching on
// its way: with them the read would miss its last update. blockchainTxId stays:
// without it the server hides Bron Lock and external wallet transactions.
func (s *TransactionsStream) catchUpFilter() map[string]interface{} {
	filter := maps.Clone(s.query)
	delete(filter, "assetIds")
	if s.activeOnly() {
		delete(filter, "isTerminated")
	}
	return filter
}

func (s *TransactionsStream) activeOnly() bool { return fmt.Sprint(s.query["isTerminated"]) == "false" }

func (s *TransactionsStream) readUpdates(ctx context.Context, filter map[string]interface{}, from int64) (int64, error) {
	gapStart := from
	offset := 0

	for {
		query := maps.Clone(filter)
		query["updatedAtFrom"] = strconv.FormatInt(from, 10)
		query["sortBy"] = types.SortBy_UPDATED
		query["sortDirection"] = types.SortingDirection_ASC
		query["limit"] = strconv.Itoa(catchUpPageSize)
		query["offset"] = strconv.Itoa(offset)
		query["includeEvents"] = true

		var page types.Transactions
		err := s.api.http.RequestWithContext(ctx, &page, http.RequestOptions{
			Method: "GET",
			Path:   fmt.Sprintf("/workspaces/%s/transactions", s.api.workspaceID),
			Query:  query,
		})
		if err != nil {
			return 0, err
		}

		count := len(page.Transactions)
		if count == 0 {
			return from, nil
		}
		newest, _ := unixMilli(page.Transactions[count-1].UpdatedAt)

		if s.activeOnly() {
			page.Transactions = slices.DeleteFunc(page.Transactions, func(tx types.Transaction) bool {
				endedAt, ended := unixMilli(tx.TerminatedAt)
				return ended && endedAt < gapStart
			})
		}

		if !s.deliver(ctx, &page, true) {
			return 0, ctx.Err()
		}
		if count < catchUpPageSize {
			return newest, nil
		}

		if newest-1 > from {
			from, offset = newest-1, 0
		} else {
			offset += catchUpPageSize
		}
	}
}

func (s *TransactionsStream) deliver(ctx context.Context, batch *types.Transactions, replay bool) bool {
	received := len(batch.Transactions)
	batch.Transactions = slices.DeleteFunc(batch.Transactions, func(tx types.Transaction) bool {
		return !s.isNew(&tx, replay)
	})
	if received > 0 && len(batch.Transactions) == 0 {
		return true
	}

	select {
	case s.updates <- batch:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *TransactionsStream) isNew(tx *types.Transaction, replay bool) bool {
	at, ok := unixMilli(tx.UpdatedAt)
	if !ok {
		return true
	}

	last, known := s.seen[tx.TransactionID]
	if known && (at < last.at || replay && at == last.at && tx.Status == last.status) {
		return false
	}
	s.seen[tx.TransactionID] = seenUpdate{at: at, status: tx.Status}

	if s.behind {
		return true
	}
	s.cursor = max(s.cursor, at)

	if len(s.seen) > s.pruneAt {
		oldest := s.cursor - lateCommitOverlap.Milliseconds()
		maps.DeleteFunc(s.seen, func(_ string, u seenUpdate) bool { return u.at < oldest })
		s.pruneAt = 2*len(s.seen) + catchUpPageSize
	}

	return true
}

func unixMilli(value *string) (int64, bool) {
	if value == nil {
		return 0, false
	}
	at, err := strconv.ParseInt(*value, 10, 64)
	return at, err == nil
}

// splitLongLists keeps the REST query under the server's URL length limit, which
// the same filter does not meet on the WebSocket.
func splitLongLists(query map[string]interface{}) []map[string]interface{} {
	for key, value := range query {
		list, ok := value.([]interface{})
		if !ok || len(list) <= maxListInURL {
			continue
		}

		var parts []map[string]interface{}
		for chunk := range slices.Chunk(list, maxListInURL) {
			part := maps.Clone(query)
			part[key] = chunk
			parts = append(parts, splitLongLists(part)...)
		}
		return parts
	}

	return []map[string]interface{}{query}
}

func isPermanent(err error) bool {
	if apiErr, ok := errors.AsType[*http.APIError](err); ok {
		return !http.Retryable(apiErr.Status, apiErr.RetryAfter)
	}

	_, wrongType := errors.AsType[*json.UnmarshalTypeError](err)
	_, badCertificate := errors.AsType[*tls.CertificateVerificationError](err)
	return wrongType || badCertificate
}

func filterToQuery(filter interface{}) (map[string]interface{}, error) {
	raw, err := json.Marshal(filter)
	if err != nil {
		return nil, err
	}

	query := map[string]interface{}{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&query); err != nil || query == nil {
		return map[string]interface{}{}, nil
	}

	for key, value := range query {
		switch value := value.(type) {
		case json.Number:
			query[key] = value.String()
		case string:
			if strings.HasSuffix(key, "Ids") {
				ids := []interface{}{}
				for id := range strings.SplitSeq(value, ",") {
					ids = append(ids, id)
				}
				query[key] = ids
			}
		}
	}

	return query, nil
}
