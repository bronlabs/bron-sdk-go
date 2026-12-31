package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bronlabs/bron-sdk-go/sdk/auth"
	sdkhttp "github.com/bronlabs/bron-sdk-go/sdk/http"
	"github.com/bronlabs/bron-sdk-go/sdk/realtime"
)

const testKey = `{"kid":"test"}`

func testSigner(auth.BronJwtOptions) (string, error) { return "jwt", nil }

type fakeAPI struct {
	t   *testing.T
	srv *httptest.Server

	mu         sync.Mutex
	subscribes []url.Values
	reads      []url.Values

	onSubscribe func(n int, conn *websocket.Conn)
	onRead      func(n int, query url.Values, w http.ResponseWriter)
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{t: t}
	upgrader := websocket.Upgrader{}

	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws" {
			f.mu.Lock()
			f.reads = append(f.reads, r.URL.Query())
			n := len(f.reads)
			f.mu.Unlock()
			f.onRead(n, r.URL.Query(), w)
			return
		}

		conn, err := upgrader.Upgrade(w, r, http.Header{"Date": {time.Now().UTC().Format(http.TimeFormat)}})
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()

		var envelope struct{ URI string }
		if err := conn.ReadJSON(&envelope); err != nil {
			return
		}
		uri, _ := url.Parse(envelope.URI)

		f.mu.Lock()
		f.subscribes = append(f.subscribes, uri.Query())
		n := len(f.subscribes)
		f.mu.Unlock()
		f.onSubscribe(n, conn)
	}))
	t.Cleanup(f.srv.Close)

	return f
}

func (f *fakeAPI) calls() (subscribes, reads []url.Values) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.subscribes), slices.Clone(f.reads)
}

func (f *fakeAPI) subscribe(ctx context.Context, filter interface{}, opts ...realtime.Option) *TransactionsStream {
	f.t.Helper()
	client := sdkhttp.NewClient(f.srv.URL, testKey)
	client.SetSigner(testSigner)
	opts = append(opts, realtime.WithSigner(testSigner), realtime.WithStableThreshold(time.Nanosecond))
	rt := realtime.NewClient(f.srv.URL, testKey, opts...)

	stream, err := NewTransactionsAPI(client, "wexample", rt).SubscribeWithFilter(ctx, filter)
	if err != nil {
		f.t.Fatalf("subscribe: %v", err)
	}
	f.t.Cleanup(func() { _ = stream.Close() })
	return stream
}

func tx(id string, at int64, status string) string {
	return fmt.Sprintf(`{"transactionId":%q,"updatedAt":"%d","status":%q}`, id, at, status)
}

func batch(txs ...string) json.RawMessage {
	return json.RawMessage(`{"transactions":[` + strings.Join(txs, ",") + `]}`)
}

func send(conn *websocket.Conn, status int, body json.RawMessage) {
	_ = conn.WriteJSON(map[string]interface{}{"status": status, "headers": map[string]string{}, "body": body})
}

func hold(conn *websocket.Conn) {
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func collect(t *testing.T, stream *TransactionsStream, want int) []string {
	t.Helper()
	var got []string
	timeout := time.After(10 * time.Second)
	for len(got) < want {
		select {
		case b, ok := <-stream.Updates():
			if !ok {
				t.Fatalf("stream closed after %v: %v", got, stream.Err())
			}
			for _, tx := range b.Transactions {
				got = append(got, tx.TransactionID+":"+string(tx.Status))
			}
		case <-timeout:
			t.Fatalf("timeout, got %v", got)
		}
	}

	select {
	case b, ok := <-stream.Updates():
		if ok && len(b.Transactions) > 0 {
			t.Fatalf("unexpected extra batch %+v after %v", b.Transactions, got)
		}
	case <-time.After(200 * time.Millisecond):
	}
	return got
}

func assertEqual(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStream_DeliversUpdatesMissedDuringReconnect(t *testing.T) {
	now := time.Now().UnixMilli()

	for _, c := range []struct {
		name   string
		filter map[string]interface{}
		first  json.RawMessage
		want   []string
	}{
		{"live only", map[string]interface{}{"limit": 0, "accountId": "a1"}, batch(), []string{"t1:signing", "t1:signed", "t2:new", "t2:new", "t3:new"}},
		{"with history", map[string]interface{}{"accountId": "a1"}, batch(tx("t00", now-86400000, "completed"), tx("t0", now-86400000, "completed")), []string{"t00:completed", "t0:completed", "t1:signing", "t1:signed", "t2:new", "t2:new", "t3:new"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeAPI(t)
			f.onSubscribe = func(n int, conn *websocket.Conn) {
				if n == 1 {
					send(conn, 200, c.first)
					send(conn, 200, batch(tx("t1", now+100, "signing")))
					return
				}
				send(conn, 200, batch())
				send(conn, 200, batch(tx("t1", now+150, "signing")))
				send(conn, 200, batch(tx("t2", now+300, "new")))
				send(conn, 200, batch(tx("t3", now+400, "new")))
				hold(conn)
			}
			f.onRead = func(_ int, _ url.Values, w http.ResponseWriter) {
				_, _ = w.Write(batch(tx("t1", now+200, "signed"), tx("t2", now+300, "new")))
			}

			got := collect(t, f.subscribe(context.Background(), c.filter), len(c.want))
			assertEqual(t, got, c.want)

			subscribes, reads := f.calls()
			if limit := subscribes[1].Get("limit"); limit != "0" {
				t.Errorf("re-subscribe limit = %q, want 0", limit)
			}
			if len(reads) != 1 {
				t.Fatalf("got %d reads, want 1", len(reads))
			}
			query := reads[0]
			from, _ := strconv.ParseInt(query.Get("updatedAtFrom"), 10, 64)
			if from > now || from < now-5000 {
				t.Errorf("updatedAtFrom = %d, now = %d", from, now)
			}
			for key, want := range map[string]string{"accountId": "a1", "sortBy": "updated", "sortDirection": "ASC", "limit": "1000", "includeEvents": "true"} {
				if query.Get(key) != want {
					t.Errorf("%s = %q, want %q", key, query.Get(key), want)
				}
			}
		})
	}
}

func TestStream_CatchUpFindsLateCommitsAndDropsRepeats(t *testing.T) {
	now := time.Now().UnixMilli()
	f := newFakeAPI(t)
	f.onSubscribe = func(n int, conn *websocket.Conn) {
		if n == 1 {
			send(conn, 200, batch())
			send(conn, 200, batch(tx("newest", now+40000, "new")))
			return
		}
		send(conn, 200, batch())
		hold(conn)
	}
	f.onRead = func(_ int, query url.Values, w http.ResponseWriter) {
		from, _ := strconv.ParseInt(query.Get("updatedAtFrom"), 10, 64)
		if from >= now+10000 {
			t.Errorf("updatedAtFrom = now+%d skips the late commit", from-now)
		}
		_, _ = w.Write(batch(tx("late", now+10000, "new"), tx("newest", now+40000, "new")))
	}

	got := collect(t, f.subscribe(context.Background(), map[string]interface{}{"limit": 0}), 2)
	assertEqual(t, got, []string{"newest:new", "late:new"})
}

func TestStream_HistoryStaysDueUntilItArrives(t *testing.T) {
	now := time.Now().UnixMilli()

	for name, status := range map[string]int{"5xx answer": 503, "dropped connection": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFakeAPI(t)
			f.onRead = func(_ int, _ url.Values, w http.ResponseWriter) {
				_, _ = w.Write(batch(tx("live", now+100, "new")))
			}
			f.onSubscribe = func(n int, conn *websocket.Conn) {
				if n == 1 {
					send(conn, 200, batch(tx("live", now+100, "new")))
					if status != 0 {
						send(conn, status, json.RawMessage(`{"error":"timeout"}`))
						hold(conn)
					}
					return
				}
				send(conn, 200, batch(tx("live", now+100, "new"), tx("old1", now-9000, "completed"), tx("old2", now-9000, "completed")))
				hold(conn)
			}

			got := collect(t, f.subscribe(context.Background(), map[string]interface{}{}), 3)
			assertEqual(t, got, []string{"live:new", "old1:completed", "old2:completed"})

			if subscribes, _ := f.calls(); subscribes[1].Has("limit") {
				t.Error("re-subscribed without the history")
			}
		})
	}
}

func TestStream_CatchUpFilters(t *testing.T) {
	now := time.Now().UnixMilli()
	ended := func(id string, endedAt int64) string {
		return strings.Replace(tx(id, now+100, "completed"), "{", fmt.Sprintf(`{"terminatedAt":"%d",`, endedAt), 1)
	}
	all := []string{"t1:signed", "t2:new", "old:completed", "t1:completed", "t2:signed"}
	withoutOld := []string{"t1:signed", "t2:new", "t1:completed", "t2:signed"}

	for _, c := range []struct {
		name, key string
		value     interface{}
		wantQuery string
		wantRead  string
		want      []string
	}{
		{"active", "isTerminated", false, "false", "", withoutOld},
		{"active as a string", "isTerminated", "false", "false", "", withoutOld},
		{"ended", "isTerminated", true, "true", "true", all},
		{"asset", "assetIds", []string{"1"}, "1", "", all},
		{"blockchain transaction", "blockchainTxId", "0xabc", "0xabc", "0xabc", all},
		{"address", "toAddress", "0xabc", "0xabc", "0xabc", all},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeAPI(t)
			f.onSubscribe = func(n int, conn *websocket.Conn) {
				if n == 1 {
					send(conn, 200, batch(tx("t1", now-9000, "signed"), tx("t2", now-9000, "new")))
					return
				}
				send(conn, 200, batch())
				hold(conn)
			}
			f.onRead = func(_ int, _ url.Values, w http.ResponseWriter) {
				_, _ = w.Write(batch(ended("old", now-86400000), ended("t1", now+100), tx("t2", now+200, "signed")))
			}

			got := collect(t, f.subscribe(context.Background(), map[string]interface{}{c.key: c.value}), len(c.want))
			assertEqual(t, got, c.want)

			subscribes, reads := f.calls()
			if sent := reads[0].Get(c.key); sent != c.wantRead {
				t.Errorf("%s in the catch-up = %q, want %q", c.key, sent, c.wantRead)
			}
			for i, query := range subscribes {
				if sent := query.Get(c.key); sent != c.wantQuery {
					t.Errorf("%s in subscribe %d = %q, want %q", c.key, i+1, sent, c.wantQuery)
				}
			}
		})
	}
}

func TestStream_OneTransactionHistoryIsNotRepeated(t *testing.T) {
	now := time.Now().UnixMilli()
	f := newFakeAPI(t)
	f.onRead = func(_ int, _ url.Values, w http.ResponseWriter) { _, _ = w.Write(batch()) }
	f.onSubscribe = func(n int, conn *websocket.Conn) {
		send(conn, 200, batch(tx("t1", now-9000, "new")))
		if n == 3 {
			send(conn, 200, batch(tx("t1", now+100, "signed")))
			hold(conn)
		}
	}

	got := collect(t, f.subscribe(context.Background(), map[string]interface{}{"transactionId": "t1"}), 2)
	assertEqual(t, got, []string{"t1:new", "t1:signed"})
}

func TestStream_CatchUpSplitsLongLists(t *testing.T) {
	now := time.Now().UnixMilli()
	var ids []string
	for i := range 450 {
		ids = append(ids, fmt.Sprintf("transaction-id-number-%04d", i))
	}

	for name, value := range map[string]interface{}{"list": ids, "comma-separated": strings.Join(ids, ",")} {
		t.Run(name, func(t *testing.T) { testLongList(t, now, ids, value) })
	}
}

func testLongList(t *testing.T, now int64, ids []string, value interface{}) {
	f := newFakeAPI(t)
	f.onSubscribe = func(n int, conn *websocket.Conn) {
		send(conn, 200, batch())
		if n > 1 {
			hold(conn)
		}
	}
	f.onRead = func(_ int, query url.Values, w http.ResponseWriter) {
		if len(query.Encode()) > 8000 {
			w.WriteHeader(http.StatusRequestURITooLong)
			return
		}
		var page []string
		for id := range strings.SplitSeq(query.Get("transactionIds"), ",") {
			page = append(page, tx(id, now+100, "new"))
		}
		_, _ = w.Write(batch(page...))
	}

	got := collect(t, f.subscribe(context.Background(), map[string]interface{}{"limit": 0, "transactionIds": value}), len(ids))
	slices.Sort(got)
	if len(slices.Compact(got)) != len(ids) {
		t.Errorf("got %d distinct transactions, want %d", len(got), len(ids))
	}
}

func TestStream_KeepsLiveUpdateWithUnchangedTime(t *testing.T) {
	now := time.Now().UnixMilli()
	f := newFakeAPI(t)
	f.onSubscribe = func(n int, conn *websocket.Conn) {
		send(conn, 200, batch())
		if n > 1 {
			send(conn, 200, batch(tx("t1", now+100, "new")))
			send(conn, 200, batch(tx("t1", now+50, "stale")))
			hold(conn)
		}
	}
	f.onRead = func(_ int, _ url.Values, w http.ResponseWriter) {
		_, _ = w.Write(batch(tx("t1", now+100, "new")))
	}

	got := collect(t, f.subscribe(context.Background(), map[string]interface{}{"limit": 0}), 2)
	assertEqual(t, got, []string{"t1:new", "t1:new"})
}

func TestStream_CatchUpReadsAllPages(t *testing.T) {
	now := time.Now().UnixMilli()
	const total = 2500

	for name, step := range map[string]int64{"distinct times": 1, "same time": 0} {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			f.onSubscribe = func(n int, conn *websocket.Conn) {
				send(conn, 200, batch())
				if n > 1 {
					hold(conn)
				}
			}
			f.onRead = func(_ int, query url.Values, w http.ResponseWriter) {
				from, _ := strconv.ParseInt(query.Get("updatedAtFrom"), 10, 64)
				offset, _ := strconv.Atoi(query.Get("offset"))
				var page []string
				for i := range int64(total) {
					if at := now + 1000 + i*step; at > from {
						page = append(page, tx(fmt.Sprintf("t%d", i), at, "new"))
					}
				}
				page = page[min(offset, len(page)):]
				_, _ = w.Write(batch(page[:min(1000, len(page))]...))
			}

			got := collect(t, f.subscribe(context.Background(), map[string]interface{}{"limit": 0}), total)
			slices.Sort(got)
			if unique := len(slices.Compact(got)); unique != total {
				t.Errorf("got %d distinct transactions, want %d", unique, total)
			}
		})
	}
}

func TestStream_FailedCatchUpReconnects(t *testing.T) {
	now := time.Now().UnixMilli()

	for _, c := range []struct {
		name       string
		status     int
		retryAfter string
		wantEnd    bool
	}{
		{"503", 503, "", false},
		{"429", 429, "", false},
		{"424", 424, "", false},
		{"429 short wait", 429, "1", false},
		{"no answer", 0, "", false},
		{"429 long wait", 429, "3600", true},
		{"403", 403, "", true},
		{"unreadable answer", 200, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeAPI(t)
			f.onSubscribe = func(n int, conn *websocket.Conn) {
				send(conn, 200, batch())
				if n == 2 {
					send(conn, 200, batch(tx("live", now+90000, "new")))
				}
				if n > 1 {
					hold(conn)
				}
			}
			f.onRead = func(n int, query url.Values, w http.ResponseWriter) {
				if n == 1 {
					if c.status == 0 {
						panic(http.ErrAbortHandler)
					}
					w.Header().Set("Retry-After", c.retryAfter)
					w.WriteHeader(c.status)
					_, _ = w.Write([]byte(`{"transactions":"wrong type"}`))
					return
				}
				if from, _ := strconv.ParseInt(query.Get("updatedAtFrom"), 10, 64); from > now {
					t.Errorf("updatedAtFrom moved past the gap: now+%d", from-now)
				}
				_, _ = w.Write(batch(tx("missed", now+100, "new"), tx("live", now+90000, "new")))
			}

			reported := make(chan error, 10)
			stream := f.subscribe(context.Background(), map[string]interface{}{"limit": 0},
				realtime.WithLifecycleHandler(func(evt realtime.LifecycleEvent) {
					if evt.Kind == realtime.EventDisconnected {
						reported <- evt.Err
					}
				}))

			if c.wantEnd {
				for range stream.Updates() {
				}
				if stream.Err() == nil {
					t.Error("stream ended without an error")
				}
				return
			}

			assertEqual(t, collect(t, stream, 2), []string{"live:new", "missed:new"})
			<-reported
			if err := <-reported; !strings.Contains(err.Error(), "missed during a reconnect") {
				t.Errorf("reported %v", err)
			}
		})
	}
}

func TestStream_SubscribeErrorStatus(t *testing.T) {
	for _, c := range []struct {
		status  int
		wantEnd bool
	}{{424, false}, {429, false}, {500, false}, {503, false}, {400, true}, {403, true}, {404, true}} {
		t.Run(strconv.Itoa(c.status), func(t *testing.T) {
			t.Parallel()
			f := newFakeAPI(t)
			f.onSubscribe = func(n int, conn *websocket.Conn) {
				if n == 1 {
					send(conn, c.status, json.RawMessage(`{"error":"some-error"}`))
				} else {
					send(conn, 200, batch(tx("t1", 1, "new"), tx("t2", 1, "new")))
				}
				hold(conn)
			}

			started := time.Now()
			stream := f.subscribe(context.Background(), map[string]interface{}{})

			if !c.wantEnd {
				assertEqual(t, collect(t, stream, 2), []string{"t1:new", "t2:new"})
				if elapsed := time.Since(started); elapsed < 900*time.Millisecond {
					t.Errorf("retried after %s, want a pause", elapsed)
				}
				if subscribes, _ := f.calls(); subscribes[1].Has("limit") {
					t.Error("history was skipped although it had never been delivered")
				}
				return
			}

			for range stream.Updates() {
			}
			if err := stream.Err(); err == nil || !strings.Contains(err.Error(), strconv.Itoa(c.status)) {
				t.Errorf("err = %v, want status %d", err, c.status)
			}
			if subscribes, _ := f.calls(); len(subscribes) != 1 {
				t.Errorf("subscribed %d times, want 1", len(subscribes))
			}
		})
	}
}

func TestStream_CloseDuringCatchUp(t *testing.T) {
	f := newFakeAPI(t)
	reading := make(chan struct{})
	f.onSubscribe = func(n int, conn *websocket.Conn) {
		send(conn, 200, batch())
		if n > 1 {
			hold(conn)
		}
	}
	f.onRead = func(n int, _ url.Values, w http.ResponseWriter) {
		if n == 1 {
			close(reading)
		}
		w.WriteHeader(503)
	}

	stream := f.subscribe(context.Background(), map[string]interface{}{"limit": 0})
	<-reading
	_ = stream.Close()

	timeout := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-stream.Updates():
			if !ok {
				if err := stream.Err(); err != nil {
					t.Errorf("err = %v after Close", err)
				}
				return
			}
		case <-timeout:
			t.Fatal("Updates did not close")
		}
	}
}

func TestStream_SubscribeRetryAfter(t *testing.T) {
	for _, c := range []struct {
		retryAfter string
		wantEnd    bool
	}{
		{"2", false},
		{"900", true},
		{time.Now().Add(time.Hour).UTC().Format(http.TimeFormat), true},
	} {
		t.Run(c.retryAfter, func(t *testing.T) {
			t.Parallel()
			f := newFakeAPI(t)
			f.onRead = func(_ int, _ url.Values, w http.ResponseWriter) { _, _ = w.Write(batch()) }
			f.onSubscribe = func(n int, conn *websocket.Conn) {
				if n == 1 {
					_ = conn.WriteJSON(map[string]interface{}{"status": 429, "headers": map[string]string{"retry-after": c.retryAfter}, "body": map[string]string{"error": "too-many-requests"}})
				} else {
					send(conn, 200, batch(tx("t1", 1, "new"), tx("t2", 1, "new")))
				}
				hold(conn)
			}

			started := time.Now()
			stream := f.subscribe(context.Background(), map[string]interface{}{})
			if c.wantEnd {
				for range stream.Updates() {
				}
				apiErr, ok := errors.AsType[*sdkhttp.APIError](stream.Err())
				if !ok || apiErr.Status != 429 || apiErr.Code != "too-many-requests" || apiErr.RetryAfter < 800*time.Second {
					t.Errorf("err = %#v", stream.Err())
				}
				return
			}

			collect(t, stream, 2)
			if elapsed := time.Since(started); elapsed < 1900*time.Millisecond {
				t.Errorf("retried after %s, want 2s", elapsed)
			}
		})
	}
}

func TestStream_NumericDateFilter(t *testing.T) {
	f := newFakeAPI(t)
	f.onSubscribe = func(_ int, conn *websocket.Conn) { hold(conn) }

	f.subscribe(context.Background(), map[string]interface{}{"createdAtFrom": int64(1798664277000)})

	for range 100 {
		if subscribes, _ := f.calls(); len(subscribes) == 1 {
			if got := subscribes[0].Get("createdAtFrom"); got != "1798664277000" {
				t.Errorf("createdAtFrom = %q", got)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no subscribe")
}
