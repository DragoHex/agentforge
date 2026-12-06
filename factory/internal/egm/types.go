package egm

import "time"

type Severity string

const (
	SeverityBlocker Severity = "Blocker"
	SeverityMajor   Severity = "Major"
	SeverityNit     Severity = "Nit"
)

type ReviewLens string

const (
	LensZoomOut                 ReviewLens = "zoom_out"
	LensComprehension           ReviewLens = "comprehension"
	LensDesignCritic            ReviewLens = "design_critic"
	LensImplementationReadiness ReviewLens = "implementation_readiness"
)

type Finding struct {
	Title          string     `json:"title"`
	Severity       Severity   `json:"severity"`
	Lens           ReviewLens `json:"lens"`
	Scope          string     `json:"scope,omitempty"`
	Description    string     `json:"description"`
	Recommendation string     `json:"recommendation"`
}

type Verdict string

const (
	VerdictReady         Verdict = "READY"
	VerdictNeedsRevision Verdict = "NEEDS_REVISION"
)

type ReviewReport struct {
	Verdict               Verdict   `json:"verdict"`
	Findings              []Finding `json:"findings"`
	RawMarkdown           string    `json:"raw_markdown"`
	TotalPromptTokens     int       `json:"total_prompt_tokens"`
	TotalCompletionTokens int       `json:"total_completion_tokens"`
	TotalCostUSD          float64   `json:"total_cost_usd"`
	CreatedAt             time.Time `json:"created_at"`
}

func (r *ReviewReport) BlockerCount() int {
	count := 0
	for _, f := range r.Findings {
		if f.Severity == SeverityBlocker {
			count++
		}
	}
	return count
}

func (r *ReviewReport) MajorCount() int {
	count := 0
	for _, f := range r.Findings {
		if f.Severity == SeverityMajor {
			count++
		}
	}
	return count
}

func (r *ReviewReport) NitCount() int {
	count := 0
	for _, f := range r.Findings {
		if f.Severity == SeverityNit {
			count++
		}
	}
	return count
}
