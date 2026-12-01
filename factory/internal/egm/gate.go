package egm

// EvaluateReadiness checks if the review report satisfies the EGM readiness gate.
// If there are zero Blocker findings, it returns VerdictReady.
// Otherwise, it returns VerdictNeedsRevision.
func EvaluateReadiness(report *ReviewReport) Verdict {
	if report == nil {
		return VerdictNeedsRevision
	}
	if report.BlockerCount() == 0 {
		return VerdictReady
	}
	return VerdictNeedsRevision
}
