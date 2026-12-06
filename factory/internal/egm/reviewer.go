package egm

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
)

// ReviewDesignDoc reads the task's spec file and executes the 4-lens Goldfish review swarm.
func ReviewDesignDoc(ctx context.Context, task *db.Task, adapter adapters.AgentAdapter) (*ReviewReport, error) {
	if adapter == nil {
		return nil, fmt.Errorf("no adapter provided for goldfish review")
	}

	specContent := ""
	if task.SpecPath != "" {
		path := task.SpecPath
		if !filepath.IsAbs(path) && task.RepoPath != "" {
			path = filepath.Join(task.RepoPath, path)
		}
		if data, err := os.ReadFile(path); err == nil {
			specContent = string(data)
		}
	}

	if strings.TrimSpace(specContent) == "" {
		specContent = task.Prompt
	}

	return ReviewSpecContent(ctx, task.ID, specContent, adapter)
}

type lensTask struct {
	lens   ReviewLens
	prompt string
}

func isWebSpec(content string) bool {
	lower := strings.ToLower(content)
	keywords := []string{
		"solidjs", "solid-js", "vite", "react", "vue", "svelte", "nextjs", "nuxt",
		"frontend", "web application", "single-page application", "spa", "package.json",
		"html", "css", "ui dashboard", "web dashboard", "browser",
	}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// ReviewSpecContent runs 4 parallel isolated Goldfish reviews on specContent.
func ReviewSpecContent(ctx context.Context, taskID, specContent string, adapter adapters.AgentAdapter) (*ReviewReport, error) {
	if adapter == nil {
		return nil, fmt.Errorf("no adapter provided for review")
	}

	designCriticStandard := StandardFeatureSpec
	implementationStandard := StandardImplementationReadiness
	if isWebSpec(specContent) {
		designCriticStandard = fmt.Sprintf("%s\n\n=== WEB APPLICATION STANDARD ===\n%s", StandardFeatureSpec, StandardWebApp)
		implementationStandard = fmt.Sprintf("%s\n\n=== WEB APPLICATION STANDARD ===\n%s", StandardImplementationReadiness, StandardWebApp)
	}

	tasks := []lensTask{
		{
			lens: LensZoomOut,
			prompt: fmt.Sprintf(`You are an isolated Goldfish Reviewer operating with ZERO prior context.
Evaluate the following specification against the Zoom Out standard (YAGNI, simplicity, codebase reuse).

=== STANDARD ===
%s
================

=== SPECIFICATION ===
%s
=====================

Report any findings prioritized by Severity (Blocker, Major, Nit) following the format:
### [Issue Title] - Severity: [Blocker | Major | Nit]
* **Reviewer Lens:** zoom_out
* **Affected Scope:** [Section or line]
* **Discrepancy Description**: [Description]
* **Rationale & Recommendation**: [Recommendation]`,
				StandardZoomOut, specContent),
		},
		{
			lens: LensComprehension,
			prompt: fmt.Sprintf(`You are an isolated Goldfish Reviewer operating with ZERO prior context.
Audit the following specification for comprehension: self-containment, missing assumptions, clarity, and unexplained jargon.

=== PERSONA INSTRUCTIONS ===
%s
============================

=== SPECIFICATION ===
%s
=====================

Report any findings prioritized by Severity (Blocker, Major, Nit) following the format:
### [Issue Title] - Severity: [Blocker | Major | Nit]
* **Reviewer Lens:** comprehension
* **Affected Scope:** [Section or line]
* **Discrepancy Description**: [Description]
* **Rationale & Recommendation**: [Recommendation]`,
				AgentComprehension, specContent),
		},
		{
			lens: LensDesignCritic,
			prompt: fmt.Sprintf(`You are an isolated Goldfish Reviewer operating with ZERO prior context.
Audit the following specification for system design integrity, failure modes, scale bottlenecks, and security risks.

=== STANDARD ===
%s
================

=== SPECIFICATION ===
%s
=====================

Report any findings prioritized by Severity (Blocker, Major, Nit) following the format:
### [Issue Title] - Severity: [Blocker | Major | Nit]
* **Reviewer Lens:** design_critic
* **Affected Scope:** [Section or line]
* **Discrepancy Description**: [Description]
* **Rationale & Recommendation**: [Recommendation]`,
				designCriticStandard, specContent),
		},
		{
			lens: LensImplementationReadiness,
			prompt: fmt.Sprintf(`You are an isolated Goldfish Reviewer operating with ZERO prior context.
Audit the following specification for implementation readiness: exact file paths, signatures, test cases, and atomic task checklists.

=== STANDARD ===
%s
================

=== SPECIFICATION ===
%s
=====================

Report any findings prioritized by Severity (Blocker, Major, Nit) following the format:
### [Issue Title] - Severity: [Blocker | Major | Nit]
* **Reviewer Lens:** implementation_readiness
* **Affected Scope:** [Section or line]
* **Discrepancy Description**: [Description]
* **Rationale & Recommendation**: [Recommendation]`,
				implementationStandard, specContent),
		},
	}

	var wg sync.WaitGroup
	type lensResult struct {
		lens   ReviewLens
		output string
		result adapters.ExecutionResult
		err    error
	}

	results := make([]lensResult, len(tasks))

	for i, lt := range tasks {
		wg.Add(1)
		go func(idx int, t lensTask) {
			defer wg.Done()
			var logBuf bytes.Buffer
			cfg := adapters.RunConfig{
				TaskID:    fmt.Sprintf("%s-%s", taskID, t.lens),
				Prompt:    t.prompt,
				Tier:      "fast",
				LogWriter: &logBuf,
			}
			execRes, err := adapter.Execute(ctx, cfg)
			results[idx] = lensResult{
				lens:   t.lens,
				output: logBuf.String(),
				result: execRes,
				err:    err,
			}
		}(i, lt)
	}

	wg.Wait()

	var allFindings []Finding
	var totalPrompt, totalCompl int
	var totalCost float64
	for _, res := range results {
		totalPrompt += res.result.PromptTokens
		totalCompl += res.result.CompletionTokens
		totalCost += res.result.CostUSD
		if res.err == nil && res.output != "" {
			findings := ParseFindingsFromText(res.output, res.lens)
			allFindings = append(allFindings, findings...)
		}
	}

	report := &ReviewReport{
		Findings:              allFindings,
		TotalPromptTokens:     totalPrompt,
		TotalCompletionTokens: totalCompl,
		TotalCostUSD:          totalCost,
		CreatedAt:             time.Now(),
	}
	report.Verdict = EvaluateReadiness(report)
	report.RawMarkdown = CompileMarkdownReport(report)

	return report, nil
}

var (
	headerRegex = regexp.MustCompile(`(?i)###\s*(.*?)(?:-\s*Severity:\s*|\s*\[Severity:\s*|\s*Severity:\s*)(Blocker|Major|Nit)`)
	inlineSev   = regexp.MustCompile(`(?i)(?:Severity|SEVERITY):\s*(Blocker|Major|Nit)`)
)

// ParseFindingsFromText extracts structured findings from reviewer output text.
func ParseFindingsFromText(text string, defaultLens ReviewLens) []Finding {
	var findings []Finding
	blocks := strings.Split(text, "### ")

	for _, block := range blocks {
		trimmed := strings.TrimSpace(block)
		if trimmed == "" {
			continue
		}

		lines := strings.Split(trimmed, "\n")
		titleLine := lines[0]

		var sev Severity
		var title string

		if match := headerRegex.FindStringSubmatch("### " + titleLine); len(match) == 3 {
			title = strings.TrimSpace(match[1])
			sev = parseSeverity(match[2])
		} else if match := inlineSev.FindStringSubmatch(trimmed); len(match) == 2 {
			title = strings.TrimSpace(titleLine)
			sev = parseSeverity(match[1])
		}

		if sev == "" {
			// Check if block explicitly mentions Blocker / Major / Nit
			if strings.Contains(strings.ToLower(trimmed), "blocker") {
				sev = SeverityBlocker
				title = strings.TrimSpace(titleLine)
			} else if strings.Contains(strings.ToLower(trimmed), "major") {
				sev = SeverityMajor
				title = strings.TrimSpace(titleLine)
			} else if strings.Contains(strings.ToLower(trimmed), "nit") {
				sev = SeverityNit
				title = strings.TrimSpace(titleLine)
			}
		}

		if sev != "" {
			title = strings.Trim(title, "[]* ")
			scope := extractField(trimmed, "Affected Scope")
			desc := extractField(trimmed, "Discrepancy Description")
			rec := extractField(trimmed, "Rationale & Recommendation")
			if desc == "" {
				desc = strings.TrimSpace(trimmed)
			}

			findings = append(findings, Finding{
				Title:          title,
				Severity:       sev,
				Lens:           defaultLens,
				Scope:          scope,
				Description:    desc,
				Recommendation: rec,
			})
		}
	}

	return findings
}

func parseSeverity(s string) Severity {
	switch strings.ToLower(s) {
	case "blocker":
		return SeverityBlocker
	case "major":
		return SeverityMajor
	default:
		return SeverityNit
	}
}

func extractField(text, fieldName string) string {
	pattern := fmt.Sprintf(`(?i)\*\*\s*%s\s*[:*]+\s*(.*)`, regexp.QuoteMeta(fieldName))
	re := regexp.MustCompile(pattern)
	if match := re.FindStringSubmatch(text); len(match) == 2 {
		return strings.TrimSpace(match[1])
	}
	return ""
}

// CompileMarkdownReport synthesizes a human-readable Goldfish Review Report.
func CompileMarkdownReport(report *ReviewReport) string {
	var b strings.Builder
	b.WriteString("# EGM Goldfish Review Report\n\n")
	b.WriteString(fmt.Sprintf("**Verdict:** %s\n", report.Verdict))
	b.WriteString(fmt.Sprintf("**Blockers:** %d | **Majors:** %d | **Nits:** %d\n",
		report.BlockerCount(), report.MajorCount(), report.NitCount()))
	b.WriteString(fmt.Sprintf("**Reviewed At:** %s\n\n", report.CreatedAt.Format("2006-01-02 15:04:05")))

	if len(report.Findings) == 0 {
		b.WriteString("No architectural blockers or defects detected. Specification is implementation ready.\n")
		return b.String()
	}

	b.WriteString("## Prioritized Findings\n\n")

	// Group by Severity: Blocker -> Major -> Nit
	for _, targetSev := range []Severity{SeverityBlocker, SeverityMajor, SeverityNit} {
		for _, f := range report.Findings {
			if f.Severity == targetSev {
				b.WriteString(fmt.Sprintf("### %s - Severity: %s\n", f.Title, f.Severity))
				b.WriteString(fmt.Sprintf("* **Reviewer Lens:** `%s`\n", f.Lens))
				if f.Scope != "" {
					b.WriteString(fmt.Sprintf("* **Affected Scope:** %s\n", f.Scope))
				}
				b.WriteString(fmt.Sprintf("* **Discrepancy Description:** %s\n", f.Description))
				if f.Recommendation != "" {
					b.WriteString(fmt.Sprintf("* **Recommendation:** %s\n", f.Recommendation))
				}
				b.WriteString("\n")
			}
		}
	}

	return b.String()
}
