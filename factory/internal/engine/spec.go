package engine

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type ParsedSpec struct {
	Title              string   `json:"title"`
	Goal               string   `json:"goal"`
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	Tasks              []string `json:"tasks"` // Pending (unchecked) tasks
}

func (s *ParsedSpec) FirstPendingTask() string {
	if len(s.Tasks) > 0 {
		return s.Tasks[0]
	}
	return ""
}

func ParseSpecFile(path string) (*ParsedSpec, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open spec file %q: %w", path, err)
	}
	defer file.Close()

	spec := &ParsedSpec{
		AcceptanceCriteria: make([]string, 0),
		Tasks:              make([]string, 0),
	}
	scanner := bufio.NewScanner(file)
	currentSection := ""

	for scanner.Scan() {
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)

		if strings.HasPrefix(line, "# ") {
			spec.Title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
			continue
		}
		if strings.HasPrefix(line, "## ") {
			currentSection = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "## ")))
			continue
		}

		switch currentSection {
		case "goal":
			if line != "" {
				if spec.Goal == "" {
					spec.Goal = line
				} else {
					spec.Goal += " " + line
				}
			}
		case "acceptance criteria":
			if strings.HasPrefix(line, "- ") {
				acText := strings.TrimSpace(strings.TrimPrefix(line, "- "))
				spec.AcceptanceCriteria = append(spec.AcceptanceCriteria, acText)
			}
		case "tasks":
			// Only capture unchecked boxes: - [ ]
			if strings.HasPrefix(line, "- [ ]") {
				taskText := strings.TrimSpace(strings.TrimPrefix(line, "- [ ]"))
				spec.Tasks = append(spec.Tasks, taskText)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading spec file %q: %w", path, err)
	}

	return spec, nil
}

// MarkTaskChecked updates '- [ ]' to '- [x]' for taskText in specPath.
func MarkTaskChecked(specPath, taskText string) error {
	data, err := os.ReadFile(specPath)
	if err != nil {
		return fmt.Errorf("failed to read spec file: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	found := false

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- [ ]") && strings.Contains(line, taskText) {
			lines[i] = strings.Replace(line, "- [ ]", "- [x]", 1)
			found = true
			break
		}
	}

	if !found {
		return fmt.Errorf("task %q not found or already checked in %s", taskText, specPath)
	}

	if err := os.WriteFile(specPath, []byte(strings.Join(lines, "\n")), 0644); err != nil {
		return fmt.Errorf("failed to save updated spec file: %w", err)
	}

	return nil
}
