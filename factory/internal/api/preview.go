package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

type previewInstance struct {
	server   *http.Server
	listener net.Listener
	url      string
	port     int
	dir      string
}

type PreviewManager struct {
	mu        sync.Mutex
	instances map[string]*previewInstance
}

func NewPreviewManager() *PreviewManager {
	return &PreviewManager{
		instances: make(map[string]*previewInstance),
	}
}

// FindWebDir inspects worktreePath for web build output directories or root index.html.
func FindWebDir(worktreePath string) (string, error) {
	candidates := []string{
		filepath.Join(worktreePath, "dist"),
		filepath.Join(worktreePath, "build"),
		filepath.Join(worktreePath, "out"),
		filepath.Join(worktreePath, "public"),
		worktreePath,
	}

	for _, cand := range candidates {
		indexFile := filepath.Join(cand, "index.html")
		if info, err := os.Stat(indexFile); err == nil && !info.IsDir() {
			return cand, nil
		}
	}

	return "", fmt.Errorf("no web build directory or index.html found in worktree")
}

func (pm *PreviewManager) Start(taskID, worktreePath string) (string, int, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	// Return existing running preview if available
	if inst, ok := pm.instances[taskID]; ok {
		return inst.url, inst.port, nil
	}

	webDir, err := FindWebDir(worktreePath)
	if err != nil {
		return "", 0, err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", 0, fmt.Errorf("failed to allocate ephemeral port: %w", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d", port)

	server := &http.Server{
		Handler: http.FileServer(http.Dir(webDir)),
	}

	inst := &previewInstance{
		server:   server,
		listener: listener,
		url:      url,
		port:     port,
		dir:      webDir,
	}
	pm.instances[taskID] = inst

	go func() {
		_ = server.Serve(listener)
	}()

	return url, port, nil
}

func (pm *PreviewManager) Stop(taskID string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	inst, ok := pm.instances[taskID]
	if !ok {
		return nil
	}

	delete(pm.instances, taskID)
	return inst.server.Shutdown(context.Background())
}

func (pm *PreviewManager) Get(taskID string) (string, int, bool) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	inst, ok := pm.instances[taskID]
	if !ok {
		return "", 0, false
	}
	return inst.url, inst.port, true
}
