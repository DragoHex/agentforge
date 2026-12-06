package egm_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/egm"
)

type promptCapturingReviewer struct {
	mu              sync.Mutex
	capturedPrompts []string
}

func (p *promptCapturingReviewer) Name() string { return "capture" }
func (p *promptCapturingReviewer) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	p.mu.Lock()
	p.capturedPrompts = append(p.capturedPrompts, cfg.Prompt)
	p.mu.Unlock()
	if cfg.LogWriter != nil {
		_, _ = cfg.LogWriter.Write([]byte("No findings.\n"))
	}
	return adapters.ExecutionResult{ExitCode: 0}, nil
}

func TestEGM_WebStackDetection_SelectsWebAppStandard(t *testing.T) {
	// 1. Non-web backend spec
	backendSpec := "# Feature: Database Connection Pool\n\n## Overview\nPostgreSQL connection pool in Go."
	backendReviewer := &promptCapturingReviewer{}
	_, err := egm.ReviewSpecContent(context.Background(), "task-backend", backendSpec, backendReviewer)
	if err != nil {
		t.Fatal(err)
	}

	backendReviewer.mu.Lock()
	for _, p := range backendReviewer.capturedPrompts {
		if strings.Contains(p, "Web Application Standard") {
			t.Errorf("backend spec should NOT include Web Application Standard rubric")
		}
	}
	backendReviewer.mu.Unlock()

	// 2. Web frontend spec (SolidJS + Vite)
	webSpec := "# Feature: Interactive Web Dashboard\n\n## Overview\nSingle-page application in SolidJS and Vite with theme toggle."
	webReviewer := &promptCapturingReviewer{}
	_, err = egm.ReviewSpecContent(context.Background(), "task-web", webSpec, webReviewer)
	if err != nil {
		t.Fatal(err)
	}

	webReviewer.mu.Lock()
	foundWebStandard := false
	for _, p := range webReviewer.capturedPrompts {
		if strings.Contains(p, "Web Application Standard") {
			foundWebStandard = true
			break
		}
	}
	webReviewer.mu.Unlock()

	if !foundWebStandard {
		t.Errorf("expected Web Application Standard to be injected for web frontend spec")
	}
}
