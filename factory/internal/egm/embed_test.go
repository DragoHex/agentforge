package egm_test

import (
	"strings"
	"testing"

	"agentforge/factory/internal/egm"
)

func TestEGM_Embed_AllPersonasAndStandardsLoaded(t *testing.T) {
	assets := map[string]string{
		"AgentZoomOut":                    egm.AgentZoomOut,
		"AgentComprehension":              egm.AgentComprehension,
		"AgentDesignCritic":               egm.AgentDesignCritic,
		"AgentImplementationReadiness":    egm.AgentImplementationReadiness,
		"AgentSynthesizer":                egm.AgentSynthesizer,
		"StandardZoomOut":                 egm.StandardZoomOut,
		"StandardFeatureSpec":             egm.StandardFeatureSpec,
		"StandardImplementationReadiness": egm.StandardImplementationReadiness,
		"TemplateDesignDoc":               egm.TemplateDesignDoc,
	}

	for name, content := range assets {
		if strings.TrimSpace(content) == "" {
			t.Errorf("asset %s is empty", name)
		}
	}

	if !strings.Contains(egm.TemplateDesignDoc, "## Critical User Journeys (CUJs)") {
		t.Errorf("TemplateDesignDoc missing expected section")
	}
	if !strings.Contains(egm.StandardFeatureSpec, "Feature Specification Standard") {
		t.Errorf("StandardFeatureSpec missing expected title")
	}
}
