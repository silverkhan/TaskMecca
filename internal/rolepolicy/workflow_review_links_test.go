package rolepolicy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkflowDecisionIndexResumesColdDiscovery(t *testing.T) {
	project := t.TempDir()
	dir := filepath.Join(project, "_task_mecca", "data", "contract_decisions", "events")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(id, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for n := 0; n < 2050; n++ {
		id := fmt.Sprintf("unrelated-%04d", n)
		write(id, fmt.Sprintf(`{"event_id":%q,"task_id":"Z-999","kind":"execution_approved"}`, id))
	}
	write("linked", `{"event_id":"linked","task_id":"B-101","kind":"worker_metadata"}`)
	write("broken", "{")
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := workflowDecisions(ctx, project, "B-101"); !errors.Is(err, errWorkflowDecisionIncomplete) {
			t.Fatalf("cold request %d skipped bounded discovery: %v", i, err)
		}
	}
	decisions, err := workflowDecisions(ctx, project, "B-101")
	if len(decisions) != 1 || decisions[0].EventID != "linked" || !errors.Is(err, errWorkflowDecisionIncomplete) {
		t.Fatalf("third request did not finish discovery despite unrelated damage: %+v, %v", decisions, err)
	}
	// Correcting an existing file does not update the directory's timestamp.
	write("broken", `{"event_id":"broken","task_id":"Z-999","kind":"execution_approved"}`)
	if decisions, err := workflowDecisions(ctx, project, "B-101"); len(decisions) != 1 || err != nil {
		t.Fatalf("retry did not clear unrelated unreadable entry: %+v, %v", decisions, err)
	}
}
