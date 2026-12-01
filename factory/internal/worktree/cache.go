package worktree

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

var sharedCacheDirs = []string{
	"node_modules",
	"target",
	".venv",
}

func (m *Manager) repoCacheDir(repoPath string) string {
	abs, err := filepath.Abs(repoPath)
	if err != nil {
		abs = repoPath
	}
	hash := sha256.Sum256([]byte(abs))
	hashStr := hex.EncodeToString(hash[:8])
	cacheDir := filepath.Join(m.BaseDir, "cache", filepath.Base(abs)+"-"+hashStr)
	_ = os.MkdirAll(cacheDir, 0755)
	return cacheDir
}

// injectCaches symlinks cached dependency folders into the worktree if not already present.
func (m *Manager) injectCaches(repoPath, worktreePath string) {
	cacheDir := m.repoCacheDir(repoPath)

	for _, dirName := range sharedCacheDirs {
		destPath := filepath.Join(worktreePath, dirName)
		if _, err := os.Lstat(destPath); err == nil {
			// Already exists in worktree
			continue
		}

		// Check if it exists in base repo first
		repoSource := filepath.Join(repoPath, dirName)
		if info, err := os.Stat(repoSource); err == nil && info.IsDir() {
			_ = os.Symlink(repoSource, destPath)
			continue
		}

		// Otherwise check manager cache dir
		cacheSource := filepath.Join(cacheDir, dirName)
		if info, err := os.Stat(cacheSource); err == nil && info.IsDir() {
			_ = os.Symlink(cacheSource, destPath)
			continue
		}
	}
}

// SyncCache copies or promotes newly populated dependency directories from a worktree to the repo cache.
func (m *Manager) SyncCache(repoPath, worktreePath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cacheDir := m.repoCacheDir(repoPath)

	for _, dirName := range sharedCacheDirs {
		sourcePath := filepath.Join(worktreePath, dirName)
		fi, err := os.Lstat(sourcePath)
		if err != nil {
			continue
		}

		// If it's a symlink pointing to an existing directory, it's already cached!
		if fi.Mode()&os.ModeSymlink != 0 {
			continue
		}

		// If it's a real directory created inside the worktree (e.g. npm install ran inside worktree):
		if fi.IsDir() {
			destPath := filepath.Join(cacheDir, dirName)
			// Move or copy to cacheDir
			_ = os.RemoveAll(destPath)
			// Move it into cacheDir and replace worktree with a symlink
			if err := os.Rename(sourcePath, destPath); err == nil {
				_ = os.Symlink(destPath, sourcePath)
			}
		}
	}
	return nil
}
