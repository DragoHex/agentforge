package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"agentforge/factory/internal/a2a"
	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/api"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/scaffold"
	"agentforge/factory/internal/tui"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	switch command {
	case "run":
		runCmd(os.Args[2:])
	case "daemon":
		daemonCmd(os.Args[2:])
	case "tasks":
		tasksCmd(os.Args[2:])
	case "retry":
		retryCmd(os.Args[2:])
	case "approve":
		approveCmd(os.Args[2:])
	case "init":
		initCmd(os.Args[2:])
	case "tui":
		tuiCmd(os.Args[2:])
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Software Factory CLI

USAGE:
  factory run [options] <spec.md | "prompt">   Execute a task in an isolated sandbox
  factory daemon [options]                     Start the background daemon API server
  factory tui [options]                        Launch the interactive retro terminal dashboard
  factory tasks [options]                      List current tasks from database
  factory retry [options] <task_id>            Retry a failed or interrupted task
  factory approve [options] <task_id>          Approve and squash-merge a task in 'needs_review'
  factory init [dir]                           Initialize Makefile and AGENTS.md scaffolding
  factory help                                 Show this help message

OPTIONS FOR 'tasks':
  -status string     Filter tasks by status (running, pending, completed, failed, needs_review, aborted)
  -db string         SQLite database path (default "~/.factory/factory.db")

OPTIONS FOR 'retry':
  -db string         SQLite database path (default "~/.factory/factory.db")
  -sandboxes string  Base sandboxes directory (default "/tmp/factory/sandboxes")

OPTIONS FOR 'run':
  -repo string       Target Git repository path (default current directory)
  -tier string       Model tier: fast or frontier (default "fast")
  -agent string      Agent CLI: claude, cursor, or agy (default "claude")
  -reviewer string   Reviewer agent for A2A peer code review (default "cursor-reviewer")
  -no-spec           Bypass EGM pre-flight spec drafting and goldfish review
  -bin string        Custom agent binary path (default uses agent name)
  -db string         SQLite database path (default "~/.factory/factory.db")
  -sandboxes string  Base sandboxes directory (default "/tmp/factory/sandboxes")

OPTIONS FOR 'daemon':
  -port int          HTTP port to bind (default 8080)
  -concurrency int   Max concurrent agent workers (default 1)
  -reviewer string   Reviewer agent override for A2A peer code review
  -db string         SQLite database path (default "~/.factory/factory.db")

OPTIONS FOR 'tui':
  -addr string       Daemon HTTP address (default "http://127.0.0.1:8080")
  -db string         SQLite database path (default "~/.factory/factory.db")
`)
}

func defaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "factory.db"
	}
	dir := filepath.Join(home, ".factory")
	_ = os.MkdirAll(dir, 0755)
	return filepath.Join(dir, "factory.db")
}

func defaultSandboxesPath() string {
	dir := "/tmp/factory/sandboxes"
	_ = os.MkdirAll(dir, 0755)
	return dir
}

func separateArgs(args []string) ([]string, []string) {
	booleanFlags := map[string]bool{
		"-no-spec":  true,
		"--no-spec": true,
	}
	var flags []string
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			if !booleanFlags[arg] && !strings.Contains(arg, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, arg)
		}
	}
	return flags, pos
}

func buildAdapters(binPath string) (map[string]adapters.AgentAdapter, string) {
	claudeBin := "claude"
	cursorBin := "agent"
	agyBin := "agy"

	if binPath != "" {
		claudeBin = binPath
		cursorBin = binPath
		agyBin = binPath
	}

	result := map[string]adapters.AgentAdapter{
		"claude": adapters.NewClaudeAdapter(claudeBin),
		"cursor": adapters.NewCursorAdapter(cursorBin),
		"agy":    adapters.NewAgyAdapter(agyBin),
	}

	reviewer := "cursor-reviewer"
	globalPath, localPath := adapters.DefaultConfigPaths()
	cfg, err := adapters.LoadAgentsConfig(globalPath, localPath)
	if err == nil && cfg != nil {
		if cfg.Reviewer != "" {
			reviewer = cfg.Reviewer
		}
		for name, def := range cfg.Agents {
			result[name] = adapters.NewSubprocessAdapter(name, def.Command, def.Args, def.DefaultTier, def.Env)
		}
	}

	return result, reviewer
}

func isDaemonRunning(addr string) bool {
	if addr == "" {
		return false
	}
	client := &http.Client{Timeout: 150 * time.Millisecond}
	resp, err := client.Get(addr + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func reconcileOrphanedTasksIfDaemonOffline(database *db.DB, addr string) {
	if database == nil || isDaemonRunning(addr) {
		return
	}
	dangling, err := database.GetDanglingTasks(context.Background())
	if err == nil && len(dangling) > 0 {
		for _, t := range dangling {
			_ = database.UpdateTaskStatus(context.Background(), t.ID, "failed")
			_ = database.LogEvent(context.Background(), t.ID, "task_orphaned_reconciled", map[string]any{
				"previous_status": t.Status,
				"reason":          "process terminated or interrupted",
			})
		}
	}
}

func runCmd(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	repoPath := fs.String("repo", ".", "Target Git repository path")
	tier := fs.String("tier", "fast", "Model tier: fast or frontier")
	agent := fs.String("agent", "claude", "Agent CLI")
	reviewerFlag := fs.String("reviewer", "", "Reviewer agent CLI")
	noSpec := fs.Bool("no-spec", false, "Bypass EGM pre-flight spec drafting and goldfish review")
	binPath := fs.String("bin", "", "Custom agent binary path")
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	sandboxesDir := fs.String("sandboxes", defaultSandboxesPath(), "Base sandboxes directory")

	flagArgs, posArgs := separateArgs(args)
	_ = fs.Parse(flagArgs)

	if len(posArgs) < 1 {
		fmt.Fprintln(os.Stderr, "Error: missing spec file or prompt argument")
		fmt.Fprintln(os.Stderr, "Usage: factory run [options] <spec.md | \"prompt\">")
		os.Exit(1)
	}

	target := posArgs[0]
	absRepo, err := filepath.Abs(*repoPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid repo path: %v\n", err)
		os.Exit(1)
	}

	// Rule: Ensure project has Makefile and AGENTS.md before running
	_, _, _ = scaffold.EnsureProjectScaffold(absRepo)

	database, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	reconcileOrphanedTasksIfDaemonOffline(database, "http://127.0.0.1:8080")

	wtMgr, err := worktree.NewManager(*sandboxesDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize worktree manager: %v\n", err)
		os.Exit(1)
	}

	sdlcDir := ""
	if _, err := os.Stat(filepath.Join(absRepo, "sdlc")); err == nil {
		sdlcDir = filepath.Join(absRepo, "sdlc")
	}

	v := verifier.NewVerifier(sdlcDir)
	adapterMap, defaultReviewer := buildAdapters(*binPath)
	bridge := a2a.NewBridge(database, adapterMap)

	chosenReviewer := defaultReviewer
	if *reviewerFlag != "" {
		chosenReviewer = *reviewerFlag
	}

	eng := engine.NewEngine(database, wtMgr, v, adapterMap, filepath.Join(absRepo, ".factory"), sdlcDir)
	eng.SetA2ABridge(bridge)
	eng.SetReviewerAgent(chosenReviewer)
	if !*noSpec {
		eng.SetEGMEnabled(true)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	var activeTaskID string
	var activeTaskMu sync.Mutex

	go func() {
		select {
		case sig := <-sigChan:
			activeTaskMu.Lock()
			tid := activeTaskID
			activeTaskMu.Unlock()
			if tid != "" {
				fmt.Fprintf(os.Stderr, "\n==> Process interrupted by %v, terminating task [%s]...\n", sig, tid)
				_ = database.UpdateTaskStatus(context.Background(), tid, "aborted")
				_ = database.LogEvent(context.Background(), tid, "task_interrupted_by_signal", map[string]any{"signal": sig.String()})
			}
			cancel()
			os.Exit(130)
		case <-ctx.Done():
		}
	}()

	if strings.HasSuffix(target, ".md") {
		spec, err := engine.ParseSpecFile(target)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to parse spec %q: %v\n", target, err)
			os.Exit(1)
		}
		if len(spec.Tasks) == 0 {
			fmt.Printf("==> Spec %s has 0 pending tasks (all checked/completed).\n", target)
			return
		}

		fmt.Printf("==> Executing spec [%s]: %d pending tasks\n", spec.Title, len(spec.Tasks))
		for idx, taskText := range spec.Tasks {
			taskID := db.NewTaskID()
			task := &db.Task{
				ID:         taskID,
				RepoPath:   absRepo,
				BaseBranch: "main",
				TaskBranch: fmt.Sprintf("factory/%s", taskID),
				Agent:      *agent,
				Tier:       *tier,
				Status:     "pending",
				Title:      fmt.Sprintf("[%d/%d] %s: %s", idx+1, len(spec.Tasks), spec.Title, taskText),
				SpecPath:   target,
				Prompt:     fmt.Sprintf("Goal: %s\nTask: %s\nAcceptance Criteria:\n%s", spec.Goal, taskText, strings.Join(spec.AcceptanceCriteria, "\n")),
			}

			if err := database.CreateTask(ctx, task); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to record task: %v\n", err)
				os.Exit(1)
			}

			fmt.Printf("\n==> [%d/%d] Starting task [%s]: %s\n", idx+1, len(spec.Tasks), task.ID, taskText)
			activeTaskMu.Lock()
			activeTaskID = task.ID
			activeTaskMu.Unlock()

			startTime := time.Now()
			err = eng.ExecuteTask(ctx, task)
			duration := time.Since(startTime)

			activeTaskMu.Lock()
			activeTaskID = ""
			activeTaskMu.Unlock()

			if err != nil {
				fmt.Fprintf(os.Stderr, "\n==> Task FAILED after %s: %v\n", duration.Round(time.Second), err)
				os.Exit(1)
			}

			updated, _ := database.GetTask(ctx, task.ID)
			fmt.Printf("\n==> Task PASSED verification in %s!\n", duration.Round(time.Second))
			fmt.Printf("==> Status: %s | Cost: $%.4f\n", updated.Status, updated.TotalCostUSD)

			if updated.WorktreePath != "" {
				worktreeSpecPath := filepath.Join(updated.WorktreePath, target)
				if _, err := os.Stat(worktreeSpecPath); err == nil {
					_ = engine.MarkTaskChecked(worktreeSpecPath, taskText)
					_ = exec.CommandContext(ctx, "git", "-C", updated.WorktreePath, "add", target).Run()
					_ = exec.CommandContext(ctx, "git", "-C", updated.WorktreePath, "commit", "-m", fmt.Sprintf("docs: complete task %s in spec", taskText)).Run()
				}
			}
			_ = engine.MarkTaskChecked(target, taskText)
		}
		fmt.Printf("\n==> All %d tasks in spec %s completed successfully!\n", len(spec.Tasks), target)
		return
	}

	taskID := db.NewTaskID()
	task := &db.Task{
		ID:         taskID,
		RepoPath:   absRepo,
		BaseBranch: "main",
		TaskBranch: fmt.Sprintf("factory/%s", taskID),
		Agent:      *agent,
		Tier:       *tier,
		Status:     "pending",
		Title:      target,
		Prompt:     target,
	}

	if err := database.CreateTask(ctx, task); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to record task: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("==> Starting factory task [%s]: %s\n", task.ID, task.Title)
	fmt.Printf("==> Repo: %s | Agent: %s (%s)\n", task.RepoPath, task.Agent, task.Tier)

	activeTaskMu.Lock()
	activeTaskID = task.ID
	activeTaskMu.Unlock()

	startTime := time.Now()
	err = eng.ExecuteTask(ctx, task)
	duration := time.Since(startTime)

	activeTaskMu.Lock()
	activeTaskID = ""
	activeTaskMu.Unlock()

	if err != nil {
		fmt.Fprintf(os.Stderr, "\n==> Task FAILED after %s: %v\n", duration.Round(time.Second), err)
		os.Exit(1)
	}

	updated, _ := database.GetTask(ctx, task.ID)
	fmt.Printf("\n==> Task PASSED verification in %s!\n", duration.Round(time.Second))
	fmt.Printf("==> Status: %s | Tokens: %d (in) / %d (out) | Cost: $%.4f\n",
		updated.Status, updated.TotalPromptTokens, updated.TotalCompletionTokens, updated.TotalCostUSD)
	if updated.Status == "needs_review" {
		fmt.Printf("==> To approve and squash-merge to %s, run: './factory approve %s' (or press [a] in './factory tui')\n", task.BaseBranch, task.ID)
	}
}

func daemonCmd(args []string) {
	fs := flag.NewFlagSet("daemon", flag.ExitOnError)
	port := fs.Int("port", 8080, "HTTP port to bind")
	concurrency := fs.Int("concurrency", 1, "Max concurrent agent workers")
	reviewerFlag := fs.String("reviewer", "", "Reviewer agent override")
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	sandboxesDir := fs.String("sandboxes", defaultSandboxesPath(), "Base sandboxes directory")
	_ = fs.Parse(args)

	database, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(*sandboxesDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize worktree manager: %v\n", err)
		os.Exit(1)
	}

	sdlcDir := "sdlc"
	if _, err := os.Stat("factory/sdlc"); err == nil {
		sdlcDir = "factory/sdlc"
	}

	v := verifier.NewVerifier(sdlcDir)
	adapterMap, defaultReviewer := buildAdapters("")
	bridge := a2a.NewBridge(database, adapterMap)

	chosenReviewer := defaultReviewer
	if *reviewerFlag != "" {
		chosenReviewer = *reviewerFlag
	}

	eng := engine.NewEngine(database, wtMgr, v, adapterMap, ".factory", sdlcDir)
	eng.SetA2ABridge(bridge)
	eng.SetReviewerAgent(chosenReviewer)
	eng.SetEGMEnabled(true)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		fmt.Println("==> Running startup recovery sweeper for interrupted tasks...")
		if err := eng.RecoverDanglingTasks(ctx); err != nil {
			fmt.Printf("==> Recovery sweeper notice: %v\n", err)
		}
	}()

	workerPool := engine.NewWorkerPool(database, eng, *concurrency)
	go workerPool.Start(ctx)
	defer workerPool.Stop()
	fmt.Printf("==> Autonomous background worker pool active (concurrency: %d)\n", *concurrency)

	server := api.NewServer(database, eng)
	a2aRouter := a2a.NewRouter(database, bridge)
	server.MountA2A(a2aRouter)

	addr := fmt.Sprintf(":%d", *port)
	httpServer := &http.Server{
		Addr:    addr,
		Handler: server.Router(),
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		fmt.Printf("==> Factory daemon active on http://127.0.0.1%s\n", addr)
		fmt.Printf("==> A2A protocol router active on http://127.0.0.1%s/a2a/v1/message:send\n", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "Daemon server error: %v\n", err)
		}
	}()

	<-stop
	fmt.Println("\n==> Shutting down daemon gracefully...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = httpServer.Shutdown(shutdownCtx)
	fmt.Println("==> Daemon stopped.")
}

func tuiCmd(args []string) {
	fs := flag.NewFlagSet("tui", flag.ExitOnError)
	addr := fs.String("addr", "http://127.0.0.1:8080", "Factory daemon HTTP address")
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	flagArgs, _ := separateArgs(args)
	_ = fs.Parse(flagArgs)

	database, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Notice: could not open database %q: %v\n", *dbPath, err)
	}

	reconcileOrphanedTasksIfDaemonOffline(database, *addr)

	var initialTasks []db.Task
	if database != nil {
		taskList, err := database.ListTasks(context.Background())
		if err == nil {
			for _, t := range taskList {
				initialTasks = append(initialTasks, *t)
			}
		}
	}

	model := tui.NewModel(*addr, initialTasks, database)
	p := tea.NewProgram(model)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
	if database != nil {
		_ = database.Close()
	}
}

func tasksCmd(args []string) {
	fs := flag.NewFlagSet("tasks", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	statusFilter := fs.String("status", "", "Filter tasks by status")
	flagArgs, _ := separateArgs(args)
	_ = fs.Parse(flagArgs)

	database, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	reconcileOrphanedTasksIfDaemonOffline(database, "http://127.0.0.1:8080")

	var tasks []*db.Task
	if *statusFilter != "" {
		tasks, err = database.ListTasksByStatus(context.Background(), *statusFilter)
	} else {
		tasks, err = database.ListTasks(context.Background())
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to query tasks: %v\n", err)
		os.Exit(1)
	}

	if len(tasks) == 0 {
		fmt.Println("No tasks recorded.")
		return
	}

	fmt.Printf("%-18s %-25s %-12s %-10s %-12s %-8s\n", "TASK ID", "TITLE", "STATUS", "AGENT", "TOKENS", "COST")
	fmt.Println(strings.Repeat("-", 90))
	for _, t := range tasks {
		tokens := fmt.Sprintf("%d/%d", t.TotalPromptTokens, t.TotalCompletionTokens)
		cost := fmt.Sprintf("$%.4f", t.TotalCostUSD)
		title := t.Title
		if len(title) > 23 {
			title = title[:20] + "..."
		}
		fmt.Printf("%-18s %-25s %-12s %-10s %-12s %-8s\n", t.ID, title, t.Status, t.Agent, tokens, cost)
	}
}

func retryCmd(args []string) {
	fs := flag.NewFlagSet("retry", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	sandboxesDir := fs.String("sandboxes", defaultSandboxesPath(), "Base sandboxes directory")
	flagArgs, posArgs := separateArgs(args)
	_ = fs.Parse(flagArgs)

	if len(posArgs) < 1 {
		fmt.Fprintln(os.Stderr, "Usage: factory retry [options] <task_id>")
		os.Exit(1)
	}
	taskID := posArgs[0]

	database, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	ctx := context.Background()
	task, err := database.GetTask(ctx, taskID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Task not found: %s\n", taskID)
		os.Exit(1)
	}

	if task.Status == "running" || task.Status == "verifying" {
		fmt.Fprintf(os.Stderr, "Task %s is already %s\n", taskID, task.Status)
		os.Exit(1)
	}

	_ = database.ResetTaskRetry(ctx, taskID)
	_ = database.UpdateTaskStatus(ctx, taskID, "pending")
	_ = database.LogEvent(ctx, taskID, "task_manually_retried", nil)

	wtMgr, err := worktree.NewManager(*sandboxesDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize worktree manager: %v\n", err)
		os.Exit(1)
	}

	taskRepoSDLC := ""
	if _, err := os.Stat(filepath.Join(task.RepoPath, "sdlc")); err == nil {
		taskRepoSDLC = filepath.Join(task.RepoPath, "sdlc")
	}
	v := verifier.NewVerifier(taskRepoSDLC)
	adaptersMap, defaultReviewer := buildAdapters("")
	eng := engine.NewEngine(database, wtMgr, v, adaptersMap, filepath.Join(task.RepoPath, ".factory"), taskRepoSDLC)
	eng.SetReviewerAgent(defaultReviewer)

	fmt.Printf("==> Retrying task [%s]: %s (Agent: %s)\n", task.ID, task.Title, task.Agent)
	startTime := time.Now()
	err = eng.ExecuteTask(ctx, task)
	duration := time.Since(startTime)

	if err != nil {
		fmt.Fprintf(os.Stderr, "\n==> Task retry FAILED after %s: %v\n", duration.Round(time.Second), err)
		os.Exit(1)
	}

	updated, _ := database.GetTask(ctx, task.ID)
	fmt.Printf("\n==> Task retry PASSED in %s!\n", duration.Round(time.Second))
	fmt.Printf("==> Status: %s | Cost: $%.4f\n", updated.Status, updated.TotalCostUSD)
}

func initCmd(args []string) {
	targetDir := "."
	if len(args) > 0 {
		targetDir = args[0]
	}
	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid directory: %v\n", err)
		os.Exit(1)
	}
	mCreated, aCreated, err := scaffold.EnsureProjectScaffold(absDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Scaffolding failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("==> Scaffolding project at %s\n", absDir)
	if mCreated {
		fmt.Println("  + Created Makefile (verify contract)")
	} else {
		fmt.Println("  = Preserved existing Makefile")
	}
	if aCreated {
		fmt.Println("  + Created AGENTS.md (canonical agent guardrails)")
	} else {
		fmt.Println("  = Preserved existing AGENTS.md")
	}
}

func approveCmd(args []string) {
	fs := flag.NewFlagSet("approve", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	sandboxesDir := fs.String("sandboxes", defaultSandboxesPath(), "Base sandboxes directory")
	flagArgs, posArgs := separateArgs(args)
	_ = fs.Parse(flagArgs)

	if len(posArgs) < 1 {
		fmt.Fprintln(os.Stderr, "Usage: factory approve [options] <task_id>")
		os.Exit(1)
	}
	taskID := posArgs[0]

	database, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	ctx := context.Background()
	task, err := database.GetTask(ctx, taskID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Task not found: %s\n", taskID)
		os.Exit(1)
	}

	if task.Status != "needs_review" && task.Status != "spec_review" {
		fmt.Fprintf(os.Stderr, "Task %s is in status %q (expected 'needs_review' or 'spec_review')\n", taskID, task.Status)
		os.Exit(1)
	}

	wtMgr, err := worktree.NewManager(*sandboxesDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize worktree manager: %v\n", err)
		os.Exit(1)
	}

	v := verifier.NewVerifier("")
	adaptersMap, defaultReviewer := buildAdapters("")
	eng := engine.NewEngine(database, wtMgr, v, adaptersMap, filepath.Join(task.RepoPath, ".factory"), "")
	eng.SetReviewerAgent(defaultReviewer)

	// If approving a needs_review task, execute synchronously so CLI blocks until merge completes
	if task.Status == "needs_review" {
		if task.WorktreePath != "" {
			_, _ = v.CheckAndRebase(ctx, task.WorktreePath, task.BaseBranch)
		}
		if err := exec.CommandContext(ctx, "git", "-C", task.RepoPath, "checkout", task.BaseBranch).Run(); err != nil {
			fmt.Fprintf(os.Stderr, "git checkout %s failed: %v\n", task.BaseBranch, err)
			os.Exit(1)
		}
		mergeCmd := exec.CommandContext(ctx, "git", "-C", task.RepoPath, "merge", "--squash", task.TaskBranch)
		if out, err := mergeCmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "git merge --squash failed: %s (%v)\n", string(out), err)
			os.Exit(1)
		}
		commitMsg := fmt.Sprintf("feat: %s (task %s)", task.Title, task.ID)
		_ = exec.CommandContext(ctx, "git", "-C", task.RepoPath, "commit", "-m", commitMsg).Run()
		if task.WorktreePath != "" {
			_ = wtMgr.Remove(task.RepoPath, task.WorktreePath, task.TaskBranch, false)
		}
		_ = database.UpdateTaskStatus(ctx, task.ID, "completed")
		_ = database.LogEvent(ctx, task.ID, "task_approved_and_merged", nil)
	} else if err := eng.ApproveTask(ctx, taskID); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to approve task %s: %v\n", taskID, err)
		os.Exit(1)
	}

	updated, _ := database.GetTask(ctx, taskID)
	fmt.Printf("==> Successfully approved task [%s]: %s\n", task.ID, task.Title)
	fmt.Printf("==> Status: %s | Squash-merged to: %s\n", updated.Status, task.BaseBranch)
}
