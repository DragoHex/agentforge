package retro_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentforge/factory/internal/retro"
)

func TestGovernance_PruneStaleSkillsAndDeduplication(t *testing.T) {
	tempDir := t.TempDir()
	factoryDir := filepath.Join(tempDir, ".factory")
	skillsDir := filepath.Join(factoryDir, "skills")
	archiveDir := filepath.Join(factoryDir, "archive")

	// 1. Create an active (fresh) skill
	activeSkillDir := filepath.Join(skillsDir, "active-skill")
	_ = os.MkdirAll(activeSkillDir, 0755)
	activeSkillFile := filepath.Join(activeSkillDir, "SKILL.md")
	_ = os.WriteFile(activeSkillFile, []byte("---\nname: active-skill\n---\n# Active\n"), 0644)

	// 2. Create a stale skill (> 30 days old)
	staleSkillDir := filepath.Join(skillsDir, "stale-skill")
	_ = os.MkdirAll(staleSkillDir, 0755)
	staleSkillFile := filepath.Join(staleSkillDir, "SKILL.md")
	_ = os.WriteFile(staleSkillFile, []byte("---\nname: stale-skill\n---\n# Stale\n"), 0644)

	// Set mod time to 45 days ago
	oldTime := time.Now().Add(-45 * 24 * time.Hour)
	_ = os.Chtimes(staleSkillFile, oldTime, oldTime)
	_ = os.Chtimes(staleSkillDir, oldTime, oldTime)

	// 3. Create an absorbed (deduplicated) skill
	absorbedSkillDir := filepath.Join(skillsDir, "absorbed-skill")
	_ = os.MkdirAll(absorbedSkillDir, 0755)
	absorbedSkillFile := filepath.Join(absorbedSkillDir, "SKILL.md")
	_ = os.WriteFile(absorbedSkillFile, []byte("---\nname: absorbed-skill\nabsorbed_into: active-skill\n---\n# Absorbed\n"), 0644)

	// Run governance pruner with maxAgeDays = 30
	archivedCount, err := retro.PruneStaleSkills(factoryDir, 30)
	if err != nil {
		t.Fatalf("PruneStaleSkills failed: %v", err)
	}

	// Should have archived both the stale skill and the absorbed skill
	if archivedCount != 2 {
		t.Errorf("expected 2 skills archived, got %d", archivedCount)
	}

	// Active skill should remain in skillsDir
	if _, err := os.Stat(activeSkillFile); err != nil {
		t.Errorf("expected active skill to stay in skills directory: %v", err)
	}

	// Stale skill should be moved to archiveDir/stale-skill/SKILL.md
	archivedStale := filepath.Join(archiveDir, "stale-skill", "SKILL.md")
	if _, err := os.Stat(archivedStale); err != nil {
		t.Errorf("expected stale skill in archive %q: %v", archivedStale, err)
	}

	// Absorbed skill should be moved to archiveDir/absorbed-skill/SKILL.md
	archivedAbsorbed := filepath.Join(archiveDir, "absorbed-skill", "SKILL.md")
	if _, err := os.Stat(archivedAbsorbed); err != nil {
		t.Errorf("expected absorbed skill in archive %q: %v", archivedAbsorbed, err)
	}
}
