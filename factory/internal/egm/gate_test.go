package egm_test

import (
	"testing"
	"time"

	"agentforge/factory/internal/egm"
)

func TestEGM_Gate_ZeroBlockers_Passes(t *testing.T) {
	report := &egm.ReviewReport{
		Findings: []egm.Finding{
			{
				Title:       "Typo in header",
				Severity:    egm.SeverityNit,
				Lens:        egm.LensComprehension,
				Description: "Minor typo",
			},
			{
				Title:       "Add metrics section",
				Severity:    egm.SeverityMajor,
				Lens:        egm.LensDesignCritic,
				Description: "Could use explicit metrics",
			},
		},
		CreatedAt: time.Now(),
	}

	verdict := egm.EvaluateReadiness(report)
	if verdict != egm.VerdictReady {
		t.Errorf("expected VerdictReady for 0 blockers, got %s", verdict)
	}
}

func TestEGM_Gate_BlockerFound_ReturnsNeedsRevision(t *testing.T) {
	report := &egm.ReviewReport{
		Findings: []egm.Finding{
			{
				Title:       "Missing DB Migration Plan",
				Severity:    egm.SeverityBlocker,
				Lens:        egm.LensImplementationReadiness,
				Description: "Cannot implement without schema migration",
			},
		},
		CreatedAt: time.Now(),
	}

	verdict := egm.EvaluateReadiness(report)
	if verdict != egm.VerdictNeedsRevision {
		t.Errorf("expected VerdictNeedsRevision when blockers present, got %s", verdict)
	}
}

func TestEGM_Gate_NilReport_ReturnsNeedsRevision(t *testing.T) {
	verdict := egm.EvaluateReadiness(nil)
	if verdict != egm.VerdictNeedsRevision {
		t.Errorf("expected VerdictNeedsRevision for nil report, got %s", verdict)
	}
}
