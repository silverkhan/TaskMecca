package webui

import (
	stdcontext "context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const activityTestID = "0123456789abcdef0123456789abcdef"

func TestActivityTraceHTTPHeadersAndRedaction(t *testing.T) {
	project := t.TempDir()
	registerWebFixture(t, project)
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/activity?" + url.Values{"project": {project}, "task": {"B-1"}}.Encode()
	for _, id := range []string{activityTestID, "private-request-id", ""} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set(activityRequestIDHeader, id)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		wantID := ""
		if id == activityTestID {
			wantID = id
		}
		if w.Code != 200 || w.Header().Get(activityRequestIDHeader) != wantID {
			t.Fatalf("unexpected HTTP status %d or request ID %q", w.Code, w.Header().Get(activityRequestIDHeader))
		}
		timing := w.Header().Get("Server-Timing")
		if !strings.Contains(timing, "activity_read;dur=") || !strings.Contains(timing, "activity_aggregate;dur=") ||
			strings.Contains(timing, "activity_provider;dur=") != (wantID != "") {
			t.Fatalf("unexpected timing: %q", timing)
		}
	}
}

type activityLogChannel chan string

func (ch activityLogChannel) Write(p []byte) (int, error) {
	select {
	case ch <- string(p):
	default:
	}
	return len(p), nil
}

func TestActivityTraceCancellationBeforeHeadersIdentifiesActiveStage(t *testing.T) {
	journal := make(activityLogChannel, 8)
	previous := log.Writer()
	log.SetOutput(journal)
	t.Cleanup(func() { log.SetOutput(previous) })
	stages := []struct {
		stage activityReadStage
		field string
	}{
		{activityLedger, "ledger_ms"},
		{activityAggregate, "aggregate_ms"},
		{activityProvider, "provider_ms"},
		{activityResponse, "encode_write_ms"},
	}
	for _, item := range stages {
		t.Run(activityStageNames[item.stage], func(t *testing.T) {
			ctx, cancel := stdcontext.WithCancel(stdcontext.Background())
			defer cancel()
			r := httptest.NewRequest(http.MethodGet, "/api/activity?query-private=private-task", nil).WithContext(ctx)
			r.Header.Set(activityRequestIDHeader, activityTestID)
			w := httptest.NewRecorder()
			trace := newActivityRequestTrace(w, r)
			trace.enter(item.stage)
			stop := trace.watchCancellation(ctx)
			defer stop()
			time.Sleep(5 * time.Millisecond)
			cancel()
			select {
			case entry := <-journal:
				want := "id=" + activityTestID + " outcome=canceled status=0 stage=" + activityStageNames[item.stage]
				if !strings.Contains(entry, want) || strings.Contains(entry, "private") {
					t.Fatalf("unexpected terminal record: %s", entry)
				}
				_, value, _ := strings.Cut(entry, item.field+"=")
				ms, err := strconv.ParseFloat(strings.Fields(value)[0], 64)
				if err != nil || ms < 4 {
					t.Fatalf("delayed stage was not measured: %s", entry)
				}
			case <-time.After(time.Second):
				t.Fatal("no pre-header cancellation record")
			}
			trace.finish(ctx, "interrupted", 0)
			if w.Flushed || w.Body.Len() != 0 || len(journal) != 0 {
				t.Fatal("unexpected response or duplicate terminal record")
			}
		})
	}
}

func TestActivityTraceDoesNotAdvanceAfterCanceledProvider(t *testing.T) {
	journal := make(activityLogChannel, 2)
	previous := log.Writer()
	log.SetOutput(journal)
	t.Cleanup(func() { log.SetOutput(previous) })

	ctx, cancel := stdcontext.WithCancel(stdcontext.Background())
	r := httptest.NewRequest(http.MethodGet, "/api/activity", nil).WithContext(ctx)
	r.Header.Set(activityRequestIDHeader, activityTestID)
	trace := newActivityRequestTrace(httptest.NewRecorder(), r)
	trace.enter(activityAggregate)
	trace.enter(activityProvider)

	// A canceled provider can return before the cancellation callback executes.
	cancel()
	trace.enter(activityAggregate)
	trace.finish(ctx, "interrupted", 0)
	select {
	case entry := <-journal:
		if !strings.Contains(entry, `outcome=canceled status=0 stage=activity_provider last_completed="activity_aggregate"`) {
			t.Fatalf("provider cancellation was mislabeled: %s", entry)
		}
	default:
		t.Fatal("missing terminal cancellation record")
	}
}

type activityFailingWriter struct{ *httptest.ResponseRecorder }

func (activityFailingWriter) Write([]byte) (int, error) { return 0, errors.New("private write error") }

func TestActivityTraceClassifiesResponseErrors(t *testing.T) {
	w := httptest.NewRecorder()
	outcome, status := writeActivityRead(stdcontext.Background(), nil, w, make(chan int), 200)
	if outcome != "encode_error" || status != 500 || strings.Contains(w.Body.String(), "chan") {
		t.Fatalf("unexpected encoding failure: %s %d %q", outcome, status, w.Body.String())
	}
	outcome, status = writeActivityRead(stdcontext.Background(), nil, activityFailingWriter{httptest.NewRecorder()}, "payload", 200)
	if outcome != "write_error" || status != 200 {
		t.Fatalf("unexpected write failure: %s %d", outcome, status)
	}
}

func TestActivityTraceCorrelatesRealHTTPDelayAndCancellation(t *testing.T) {
	journal := make(activityLogChannel, 32)
	previous := log.Writer()
	log.SetOutput(journal)
	t.Cleanup(func() { log.SetOutput(previous) })

	for _, cancelEarly := range []bool{true, false} {
		name := "slow_complete"
		if cancelEarly {
			name = "cancel_before_headers"
		}
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			registerWebFixture(t, project)
			handler, err := Handler(project, "", "test")
			if err != nil {
				t.Fatal(err)
			}
			flight := make(chan struct{})
			workflowHandoffCache.Lock()
			workflowHandoffCache.flights[project] = flight
			workflowHandoffCache.Unlock()
			released := false
			release := func() {
				if released {
					return
				}
				released = true
				workflowHandoffCache.Lock()
				delete(workflowHandoffCache.flights, project)
				close(flight)
				workflowHandoffCache.Unlock()
			}
			defer release()

			dispatched := make(chan struct{})
			completed := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(dispatched)
				handler.ServeHTTP(w, r)
				close(completed)
			}))
			defer server.Close()
			defer release()
			ctx, cancel := stdcontext.WithCancel(stdcontext.Background())
			defer cancel()
			query := url.Values{"project": {project}, "task": {"B-1"}, "private_probe": {"private-query-value"}}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/activity?"+query.Encode(), nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set(activityRequestIDHeader, activityTestID)
			type result struct {
				status int
				id     string
				err    error
			}
			clientResult := make(chan result, 1)
			go func() {
				res, err := server.Client().Do(req)
				if err != nil {
					clientResult <- result{err: err}
					return
				}
				res.Body.Close()
				clientResult <- result{status: res.StatusCode, id: res.Header.Get(activityRequestIDHeader)}
			}()
			select {
			case <-dispatched:
			case <-time.After(4 * time.Second):
				t.Fatal("request never reached the handler")
			}

			delay := activitySlowRequest + 100*time.Millisecond
			if cancelEarly {
				delay = 150 * time.Millisecond
			}
			select {
			case <-time.After(delay):
			case res := <-clientResult:
				t.Fatalf("response arrived before the Workflow delay ended: %+v", res)
			}

			want := "outcome=ok status=200 stage=activity_encode_write last_completed=\"activity_encode_write\""
			if cancelEarly {
				cancel()
				want = "outcome=canceled status=0 stage=activity_aggregate last_completed=\"activity_read\""
			} else {
				release()
			}
			select {
			case res := <-clientResult:
				if cancelEarly {
					if res.status != 0 || !errors.Is(res.err, stdcontext.Canceled) {
						t.Fatalf("client received an unexpected HTTP result: %+v", res)
					}
				} else if res.err != nil || res.status != 200 || res.id != activityTestID {
					t.Fatalf("slow response did not echo its correlation ID: %+v", res)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("client did not finish")
			}
			select {
			case <-completed:
			case <-time.After(4 * time.Second):
				t.Fatal("handler did not terminate")
			}
			select {
			case entry := <-journal:
				if !strings.Contains(entry, "id="+activityTestID+" "+want) ||
					strings.Contains(entry, "private") || strings.Contains(entry, project) ||
					strings.Contains(entry, "B-1") {
					t.Fatalf("unexpected terminal record: %s", entry)
				}
				_, value, _ := strings.Cut(entry, "aggregate_ms=")
				ms, err := strconv.ParseFloat(strings.Fields(value)[0], 64)
				if err != nil || ms < float64(delay.Milliseconds()-75) {
					t.Fatalf("controlled delay missing from aggregate duration: %s", entry)
				}
				t.Log(strings.TrimSpace(entry))
			case <-time.After(time.Second):
				t.Fatal("missing terminal diagnostic")
			}
			if len(journal) != 0 {
				t.Fatal("duplicate terminal diagnostic")
			}
		})
	}
}

func TestActivityTraceSuppressesFastSuccessAndSanitizesDeadline(t *testing.T) {
	journal := make(activityLogChannel, 8)
	previous := log.Writer()
	log.SetOutput(journal)
	t.Cleanup(func() { log.SetOutput(previous) })
	request := httptest.NewRequest(http.MethodGet, "/api/activity", nil)
	request.Header.Set(activityRequestIDHeader, activityTestID)
	trace := newActivityRequestTrace(httptest.NewRecorder(), request)
	trace.enter(activityResponse)
	trace.finish(request.Context(), "ok", 200)
	if len(journal) != 0 {
		t.Fatal("fast successful read logged a terminal record")
	}
	// Duplicate headers and malformed strings neither echo nor get logged.
	request.Header.Add(activityRequestIDHeader, "private-request-marker")
	response := httptest.NewRecorder()
	if duplicate := newActivityRequestTrace(response, request); duplicate != nil || response.Header().Get(activityRequestIDHeader) != "" {
		t.Fatal("invalid duplicate correlation header was accepted")
	}
	request.Header.Set(activityRequestIDHeader, activityTestID)
	trace = newActivityRequestTrace(httptest.NewRecorder(), request)
	trace.enter(activityResponse)
	trace.markResponse(200)
	ctx, cancel := stdcontext.WithDeadline(request.Context(), time.Now().Add(-time.Second))
	defer cancel()
	trace.finish(ctx, "write_error", 0)
	trace.finish(ctx, "write_error", 0)
	if len(journal) != 1 {
		t.Fatalf("expected one deadline diagnostic, got %d", len(journal))
	}
	if entry := <-journal; !strings.Contains(entry, "outcome=deadline status=200 stage=activity_encode_write last_completed=\"admission\"") {
		t.Fatalf("unexpected diagnostic: %s", entry)
	}
}

func BenchmarkActivityRequestTraceFastPath(b *testing.B) {
	for _, correlated := range []bool{false, true} {
		name := "without_id"
		if correlated {
			name = "with_id"
		}
		b.Run(name, func(b *testing.B) {
			request := httptest.NewRequest(http.MethodGet, "/api/activity", nil)
			if correlated {
				request.Header.Set(activityRequestIDHeader, activityTestID)
			}
			response := httptest.NewRecorder()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				trace := newActivityRequestTrace(response, request)
				if trace != nil {
					stop := trace.watchCancellation(request.Context())
					trace.enter(activityLedger)
					trace.enter(activityAggregate)
					trace.enter(activityProvider)
					trace.enter(activityAggregate)
					_ = trace.providerTiming()
					trace.enter(activityResponse)
					trace.markResponse(200)
					stop()
					trace.finish(request.Context(), "ok", 200)
				}
			}
		})
	}
}
