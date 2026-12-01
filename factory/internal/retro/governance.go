package retro

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PruneStaleSkills scans .factory/skills/ and archives skills that have either been absorbed
// into another skill or have not been updated/referenced for more than maxAgeDays.
func PruneStaleSkills(factoryDir string, maxAgeDays int) (int, error) {
	skillsDir := filepath.Join(factoryDir, "skills")
	archiveDir := filepath.Join(factoryDir, "archive")

	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to read skills directory %q: %w", skillsDir, err)
	}

	if err := os.MkdirAll(archiveDir, 0755); err != nil {
		return 0, fmt.Errorf("failed to create archive directory %q: %w", archiveDir, err)
	}

	threshold := time.Now().Add(-time.Duration(maxAgeDays) * 24 * time.Hour)
	archivedCount := 0

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		skillDir := filepath.Join(skillsDir, entry.Name())
		skillFile := filepath.Join(skillDir, "SKILL.md")

		info, err := os.Stat(skillFile)
		if err != nil {
			continue
		}

		content, err := os.ReadFile(skillFile)
		if err != nil {
			continue
		}

		shouldArchive := false
		// 1. Check for absorbed_into in frontmatter
		if strings.Contains(string(content), "absorbed_into:") {
			shouldArchive = true
		}

		// 2. Check stale modification time
		if info.ModTime().Before(threshold) {
			shouldArchive = true
		}

		if shouldArchive {
			targetDir := filepath.Join(archiveDir, entry.Name())
			_ = os.RemoveAll(targetDir)
			if err := os.Rename(skillDir, targetDir); err != nil {
				return archivedCount, fmt.Errorf("failed to archive skill %q to %q: %w", skillDir, targetDir, err)
			}
			archivedCount++
		}
	}

	return archivedCount, nil
}
