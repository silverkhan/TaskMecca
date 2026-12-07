package activity

import "time"

// WorkflowReviewProgress keeps review outcomes, source revisions and
// verification reports separate from elapsed Activity and task lifecycle.
type WorkflowReviewProgress struct {
	LinkedCount       int                        `json:"linked_count,omitempty"`
	UnverifiedCount   int                        `json:"unverified_count,omitempty"`
	RefreshIncomplete bool                       `json:"refresh_incomplete,omitempty"`
	Diagnostics       []WorkflowReviewDiagnostic `json:"diagnostics,omitempty"`
	Status            string                     `json:"status"`
	CompletedCount    *int                       `json:"completed_count,omitempty"`
	Reviews           []WorkflowReviewResult     `json:"reviews"`
	LatestReviewed    *WorkflowReviewResult      `json:"latest_reviewed,omitempty"`
	Implementation    *WorkflowSourceRevision    `json:"implementation,omitempty"`
	ReviewState       string                     `json:"current_revision_review_state"`
	CurrentReview     *WorkflowVerification      `json:"current_revision_review,omitempty"`
	DBVerification    *WorkflowVerification      `json:"db_verification,omitempty"`
}

type WorkflowReviewDiagnostic struct {
	Stage         string `json:"stage"`
	Code          string `json:"code"`
	AffectedCount int    `json:"affected_count"`
}

type WorkflowReviewResult struct {
	Commit           string    `json:"commit"`
	Verdict          string    `json:"verdict"`
	AttemptID        string    `json:"attempt_id"`
	NativeID         string    `json:"native_id"`
	DecisionID       string    `json:"decision_id"`
	ReportSHA256     string    `json:"report_sha256"`
	LinkedAt         time.Time `json:"linked_at"`
	ResultObservedAt time.Time `json:"result_observed_at"`
	AvailableAt      time.Time `json:"available_at"`
	ResultTimeSource string    `json:"result_time_source"`
	EvidenceSource   string    `json:"evidence_source"`
	VerifiedAt       time.Time `json:"verified_at"`
	DurationMillis   *int64    `json:"duration_ms,omitempty"`
}

type WorkflowSourceRevision struct {
	Commit     string    `json:"commit"`
	Source     string    `json:"source"`
	DecisionID string    `json:"decision_id"`
	At         time.Time `json:"at"`
}

type WorkflowVerification struct {
	Status  string    `json:"status"`
	Commit  string    `json:"commit"`
	Source  string    `json:"source"`
	EventID string    `json:"event_id"`
	At      time.Time `json:"at"`
}
