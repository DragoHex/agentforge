package adapters

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type AgentDefinition struct {
	Command     string   `json:"command"`
	Args        []string `json:"args,omitempty"`
	DefaultTier string   `json:"default_tier,omitempty"`
	Env         []string `json:"env,omitempty"`
}

type AgentsConfig struct {
	Reviewer string                     `json:"reviewer,omitempty"`
	Agents   map[string]AgentDefinition `json:"agents,omitempty"`
}

func DefaultAgentsConfig() *AgentsConfig {
	return &AgentsConfig{
		Reviewer: "cursor-reviewer",
		Agents:   make(map[string]AgentDefinition),
	}
}

// LoadAgentsConfig parses global and local agents.yaml files and merges them.
func LoadAgentsConfig(globalPath, localPath string) (*AgentsConfig, error) {
	config := DefaultAgentsConfig()

	var firstErr error
	if globalPath != "" {
		if err := loadConfigFile(globalPath, config); err != nil && !os.IsNotExist(err) {
			firstErr = err
		}
	}
	if localPath != "" {
		if err := loadConfigFile(localPath, config); err != nil && !os.IsNotExist(err) {
			if firstErr == nil {
				firstErr = err
			}
		}
	}

	// Validate agents
	for name, a := range config.Agents {
		if strings.TrimSpace(a.Command) == "" {
			return config, fmt.Errorf("agent %q has empty command", name)
		}
	}

	return config, firstErr
}

func loadConfigFile(path string, target *AgentsConfig) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	// Try JSON first if file starts with {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") {
		var parsed AgentsConfig
		if err := json.Unmarshal(data, &parsed); err != nil {
			return err
		}
		mergeConfig(target, &parsed)
		return nil
	}

	// Line-based YAML parser for simple agents.yaml structure
	parsed, err := parseYAML(trimmed)
	if err != nil {
		return err
	}
	mergeConfig(target, parsed)
	return nil
}

func mergeConfig(dst, src *AgentsConfig) {
	if src.Reviewer != "" {
		dst.Reviewer = src.Reviewer
	}
	if dst.Agents == nil {
		dst.Agents = make(map[string]AgentDefinition)
	}
	for k, v := range src.Agents {
		dst.Agents[k] = v
	}
}

func parseYAML(content string) (*AgentsConfig, error) {
	cfg := &AgentsConfig{
		Agents: make(map[string]AgentDefinition),
	}

	scanner := bufio.NewScanner(strings.NewReader(content))
	var currentAgentName string
	var currentAgent AgentDefinition
	inAgents := false

	flushCurrentAgent := func() {
		if currentAgentName != "" {
			cfg.Agents[currentAgentName] = currentAgent
			currentAgentName = ""
			currentAgent = AgentDefinition{}
		}
	}

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// Top-level keys: 0 indentation
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			flushCurrentAgent()
			parts := strings.SplitN(trimmed, ":", 2)
			key := strings.TrimSpace(parts[0])
			val := ""
			if len(parts) > 1 {
				val = strings.TrimSpace(parts[1])
			}

			if key == "reviewer" {
				cfg.Reviewer = strings.Trim(val, "\"'")
				inAgents = false
			} else if key == "agents" {
				inAgents = true
			} else {
				return cfg, fmt.Errorf("line %d: unexpected top-level key %q", lineNum, key)
			}
			continue
		}

		if !inAgents {
			continue
		}

		// Sub-indentation under agents:
		// Agent name has 2 spaces (or 1 tab) and ends with ':'
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent <= 2 && strings.HasSuffix(trimmed, ":") {
			flushCurrentAgent()
			agentName := strings.TrimSuffix(trimmed, ":")
			currentAgentName = strings.TrimSpace(agentName)
			currentAgent = AgentDefinition{}
			continue
		}

		// Agent property has >= 4 spaces (or 2 tabs)
		if currentAgentName != "" {
			parts := strings.SplitN(trimmed, ":", 2)
			if len(parts) < 2 {
				continue
			}
			prop := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			valClean := strings.Trim(val, "\"'")

			switch prop {
			case "command":
				currentAgent.Command = valClean
			case "default_tier":
				currentAgent.DefaultTier = valClean
			case "args":
				currentAgent.Args = parseStringSlice(val)
			case "env":
				currentAgent.Env = parseStringSlice(val)
			}
		}
	}

	flushCurrentAgent()
	if err := scanner.Err(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func parseStringSlice(val string) []string {
	val = strings.TrimSpace(val)
	if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
		inner := strings.Trim(val, "[]")
		parts := strings.Split(inner, ",")
		var res []string
		for _, p := range parts {
			item := strings.TrimSpace(p)
			item = strings.Trim(item, "\"'")
			if item != "" {
				res = append(res, item)
			}
		}
		return res
	}
	if val != "" {
		return []string{strings.Trim(val, "\"'")}
	}
	return nil
}

func DefaultConfigPaths() (string, string) {
	home, err := os.UserHomeDir()
	global := ""
	if err == nil {
		global = filepath.Join(home, ".factory", "agents.yaml")
	}
	local := filepath.Join(".factory", "agents.yaml")
	return global, local
}
