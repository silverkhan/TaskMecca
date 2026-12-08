package webui

import (
	stdcontext "context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

const (
	activityRequestIDHeader = "X-Activity-Request-ID"
	activitySlowRequest     = time.Second
)

type activityReadStage int

const (
	activityAdmission activityReadStage = iota
	activityLedger
	activityAggregate
	activityProvider
	activityResponse
	activityStageCount
)

var activityStageNames = [activityStageCount]string{
	"admission", "activity_read", "activity_aggregate", "activity_provider", "activity_encode_write",
}

type activityRequestTrace struct {
	ctx            stdcontext.Context
	id             string
	started        time.Time
	mu             sync.Mutex
	stage          activityReadStage
	stageStarted   time.Time
	elapsed        [activityStageCount]time.Duration
	lastCompleted  string
	responseStatus int
	finished       bool
}

func newActivityRequestTrace(w http.ResponseWriter, r *http.Request) *activityRequestTrace {
	values := r.Header.Values(activityRequestIDHeader)
	if len(values) != 1 || len(values[0]) != 32 {
		return nil
	}
	id := values[0]
	if _, err := hex.DecodeString(id); err != nil {
		return nil
	}
	now := time.Now()
	w.Header().Set(activityRequestIDHeader, id)
	return &activityRequestTrace{ctx: r.Context(), id: id, started: now, stageStarted: now}
}

func (t *activityRequestTrace) watchCancellation(ctx stdcontext.Context) func() bool {
	return stdcontext.AfterFunc(ctx, func() { t.finish(ctx, "canceled", 0) })
}

func (t *activityRequestTrace) enter(stage activityReadStage) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished || t.ctx.Err() != nil {
		return
	}
	now := time.Now()
	t.elapsed[t.stage] += now.Sub(t.stageStarted)
	t.lastCompleted = activityStageNames[t.stage]
	t.stage, t.stageStarted = stage, now
}

func (t *activityRequestTrace) providerTiming() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return fmt.Sprintf(",activity_provider;dur=%.1f", t.elapsed[activityProvider].Seconds()*1000)
}

func (t *activityRequestTrace) markResponse(status int) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.finished {
		t.responseStatus = status
	}
}

func (t *activityRequestTrace) finish(ctx stdcontext.Context, outcome string, status int) {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.finished {
		t.mu.Unlock()
		return
	}
	t.finished = true
	now := time.Now()
	stage, last := activityStageNames[t.stage], t.lastCompleted
	if status == 0 {
		status = t.responseStatus
	}
	if outcome == "ok" || outcome == "http_error" {
		last = stage
	}
	elapsed := t.elapsed
	elapsed[t.stage] += now.Sub(t.stageStarted)
	t.mu.Unlock()
	if outcome == "interrupted" || outcome == "canceled" || outcome == "write_error" {
		switch {
		case errors.Is(ctx.Err(), stdcontext.DeadlineExceeded):
			outcome = "deadline"
		case errors.Is(ctx.Err(), stdcontext.Canceled):
			outcome = "canceled"
		}
	}
	total := now.Sub(t.started)
	if outcome == "ok" && total < activitySlowRequest {
		return
	}
	log.Printf("activity_request id=%s outcome=%s status=%d stage=%s last_completed=%q total_ms=%.3f admission_ms=%.3f ledger_ms=%.3f aggregate_ms=%.3f provider_ms=%.3f encode_write_ms=%.3f",
		t.id, outcome, status, stage, last, total.Seconds()*1000, elapsed[activityAdmission].Seconds()*1000, elapsed[activityLedger].Seconds()*1000,
		elapsed[activityAggregate].Seconds()*1000, elapsed[activityProvider].Seconds()*1000,
		elapsed[activityResponse].Seconds()*1000)
}

func writeActivityRead(ctx stdcontext.Context, trace *activityRequestTrace, w http.ResponseWriter, payload any, status int) (string, int) {
	body, err := json.Marshal(payload)
	if ctx.Err() != nil {
		return "interrupted", 0
	}
	if err != nil {
		trace.markResponse(http.StatusInternalServerError)
		http.Error(w, "Activity response could not be encoded", http.StatusInternalServerError)
		return "encode_error", http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	trace.markResponse(status)
	w.WriteHeader(status)
	if n, err := w.Write(body); err != nil || n != len(body) {
		return "write_error", status
	}
	if status >= http.StatusBadRequest {
		return "http_error", status
	}
	return "ok", status
}
