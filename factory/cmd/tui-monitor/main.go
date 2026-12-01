package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/tui"
)

func defaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "factory.db"
	}
	return filepath.Join(home, ".factory", "factory.db")
}

func main() {
	dbPath := flag.String("db", defaultDBPath(), "SQLite database path")
	logFile := flag.String("log", ".factory/tui-monitor.log", "Monitor log output path")
	interval := flag.Duration("interval", 1*time.Second, "Polling interval")
	flag.Parse()

	_ = os.MkdirAll(filepath.Dir(*logFile), 0755)
	logF, err := os.OpenFile(*logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to open log file: %v\n", err)
		os.Exit(1)
	}
	defer logF.Close()

	logger := func(format string, args ...any) {
		msg := fmt.Sprintf("[%s] ", time.Now().Format("15:04:05.000")) + fmt.Sprintf(format, args...) + "\n"
		_, _ = logF.WriteString(msg)
		_ = logF.Sync()
	}

	logger(">>> TUI Monitor Sub-Agent Started (polling DB: %s, interval: %v)", *dbPath, *interval)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	prevStatuses := make(map[string]string)
	prevEGMReports := make(map[string]string)

	for {
		select {
		case <-stop:
			logger("<<< TUI Monitor Sub-Agent Stopped.")
			return
		case <-ticker.C:
			database, err := db.Open(*dbPath)
			if err != nil {
				continue
			}

			ctx := context.Background()
			tasks, err := database.ListTasks(ctx)
			if err != nil {
				database.Close()
				continue
			}

			// 1. Detect task state transitions
			for _, t := range tasks {
				oldStatus, existed := prevStatuses[t.ID]
				if !existed {
					prevStatuses[t.ID] = t.Status
					logger("TASK CREATED: [%s] %q | Status: %s | Agent: %s (%s)", t.ID, t.Title, t.Status, t.Agent, t.Tier)
				} else if oldStatus != t.Status {
					prevStatuses[t.ID] = t.Status
					badge := "[IDLE]"
					switch t.Status {
					case "spec_review":
						badge = "[SPEC]"
					case "running":
						badge = "[RUN]"
					case "verifying":
						badge = "[VERIFY]"
					case "needs_review":
						badge = "[WAIT]"
					case "completed":
						badge = "[PASS]"
					case "failed":
						badge = "[FAIL]"
					case "aborted":
						badge = "[ABRT]"
					}
					logger("STATUS CHANGE: [%s] %s -> %s %s (Tok: %d/%d, Cost: $%.4f)",
						t.ID, oldStatus, t.Status, badge, t.TotalPromptTokens, t.TotalCompletionTokens, t.TotalCostUSD)
				}

				// Check EGM review reports
				if hasReport, _ := database.HasTaskEvent(ctx, t.ID, "egm_review_report"); hasReport {
					if _, reported := prevEGMReports[t.ID]; !reported {
						if payload, err := database.GetLatestEventPayload(ctx, t.ID, "egm_review_report"); err == nil && payload != "" {
							prevEGMReports[t.ID] = payload
							logger("EGM GOLDFISH REPORT: [%s]\n%s", t.ID, payload)
						}
					}
				}
			}

			// 2. Render and log TUI screen snapshot if any active tasks
			var activeCount int
			for _, t := range tasks {
				if t.Status == "running" || t.Status == "spec_review" || t.Status == "verifying" {
					activeCount++
				}
			}

			if activeCount > 0 && len(tasks) > 0 {
				var taskItems []db.Task
				for _, t := range tasks {
					taskItems = append(taskItems, *t)
				}
				model := tui.NewModel("", taskItems, database)
				rendered := model.RenderView()
				logger("--- TUI SNAPSHOT (%d active tasks) ---\n%s\n---------------------------------------", activeCount, rendered)
			}

			database.Close()
		}
	}
}
