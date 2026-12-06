package egm

import _ "embed"

// Personas
//
//go:embed assets/agents/zoom_out.md
var AgentZoomOut string

//go:embed assets/agents/comprehension.md
var AgentComprehension string

//go:embed assets/agents/design_critic.md
var AgentDesignCritic string

//go:embed assets/agents/implementation_readiness.md
var AgentImplementationReadiness string

//go:embed assets/agents/synthesizer.md
var AgentSynthesizer string

// Document Standards
//
//go:embed assets/standards/zoom-out-standard.md
var StandardZoomOut string

//go:embed assets/standards/feature-spec-standard.md
var StandardFeatureSpec string

//go:embed assets/standards/implementation-readiness-standard.md
var StandardImplementationReadiness string

//go:embed assets/standards/web-app-standard.md
var StandardWebApp string

// Design Doc Template
//
//go:embed assets/templates/design_doc.md
var TemplateDesignDoc string
