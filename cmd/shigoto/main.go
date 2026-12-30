package main

import (
	"context"
	"flag"
	"fmt"
	gh "github.com/rahul02dahiya/shigoto/internal/integrations/github"
	"github.com/rahul02dahiya/shigoto/internal/integrations/onedev"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rahul02dahiya/shigoto/internal/app"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/store"
	"github.com/rahul02dahiya/shigoto/internal/tui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "shigoto:", err)
		os.Exit(1)
	}
}
func run(args []string) error {
	flags := flag.NewFlagSet("shigoto", flag.ContinueOnError)
	path := flags.String("config", config.DefaultPath(), "trusted TOML config")
	data := flags.String("data", config.DataDir(), "private local data directory")
	project := flags.String("project", "", "project ID for add/list")
	timeout := flags.Duration("timeout", 5*time.Minute, "offline process timeout (max 30m)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	cmd := flags.Args()
	if len(cmd) == 0 {
		cmd = []string{"tui"}
	}
	if cmd[0] == "help" {
		fmt.Println("shigoto [-config path] [-data dir] [-project id] [tui|doctor|worker|list|add instruction|plan-export ID|plan-import ID|recover ID RUN_ID|recover-review ID REVIEW_ID|fixture-plan ID|process-plan ID BASE_SHA [--review]|approve ID HASH|run-fixture ID HASH|run-process ID HASH|show-run ID|review-plan ID AGENT|review-approve ID HASH|run-review ID HASH|show-review ID|commit-preview ID MESSAGE|commit-local ID HASH|issues [PAGE]]")
		return nil
	}
	cfg, err := config.Load(*path)
	if err != nil {
		return err
	}
	if cmd[0] == "doctor" {
		fmt.Printf("Config valid: %d projects, %d agents, %d modes; primary=%q\n", len(cfg.Main.Projects), len(cfg.Agents), len(cfg.Modes), cfg.Main.Primary)
		fmt.Println("Foundation build: fixture, offline process, and explicitly trusted native provider CLI.")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := store.Open(ctx, filepath.Join(*data, "shigoto.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	s := app.Service{Config: cfg, Store: db}
	if err = s.RegisterProjects(ctx); err != nil {
		return err
	}
	switch cmd[0] {
	case "worker":
		if len(cmd) != 1 {
			return fmt.Errorf("worker accepts no arguments")
		}
		fmt.Println("Dispatching explicitly approved process plans only; Ctrl+C cancels owned work.")
		return s.Work(ctx, filepath.Join(*data, "worktrees"), *timeout, func(message string) { fmt.Println(message) })
	case "review-plan":
		if len(cmd) != 3 {
			return fmt.Errorf("review-plan requires task ID and distinct reviewer agent")
		}
		r, e := s.ReviewPlan(ctx, cmd[1], cmd[2])
		if e != nil {
			return e
		}
		fmt.Printf("%s\nReview approval hash: %s\n", r.Markdown, r.Hash)
		return nil
	case "review-approve":
		if len(cmd) != 3 {
			return fmt.Errorf("review-approve requires task ID and exact review approval hash")
		}
		if e := s.ApproveReview(ctx, cmd[1], cmd[2]); e != nil {
			return e
		}
		fmt.Println("Independent review approved; not dispatched.")
		return nil
	case "run-review":
		if len(cmd) != 3 {
			return fmt.Errorf("run-review requires task ID and exact approved review hash")
		}
		if e := s.RunReview(ctx, cmd[1], cmd[2], *timeout); e != nil {
			return e
		}
		r, e := db.Review(ctx, cmd[1])
		if e != nil {
			return e
		}
		fmt.Printf("Reviewer %s reported %s; no commit.\n", r.Reviewer, r.Verdict)
		return nil
	case "show-review":
		if len(cmd) != 2 {
			return fmt.Errorf("show-review requires task ID")
		}
		r, e := db.Review(ctx, cmd[1])
		if e != nil {
			return e
		}
		fmt.Printf("Review ID: %s\nReviewer: %s\nState: %s\nVerdict: %s\nSnapshot: %s\nError: %s\n%s\n", r.ID, r.Reviewer, r.State, r.Verdict, r.SnapshotHash, r.Error, r.Logs)
		return nil
	case "commit-preview":
		if len(cmd) < 3 {
			return fmt.Errorf("commit-preview requires task ID and commit message")
		}
		c, snapshot, e := s.CommitPreview(ctx, cmd[1], strings.Join(cmd[2:], " "))
		if e != nil {
			return e
		}
		fmt.Printf("Local commit only. Branch: %s\nBase: %s\nMessage: %s\nInspect retained workspace and approve exact changes:\n", snapshot.Branch, snapshot.Base, c.Message)
		for _, change := range snapshot.Changes {
			fmt.Printf("%s %q %s\n", change.Kind, change.Path, change.Hash)
		}
		fmt.Printf("Snapshot: %s\nCommit approval hash: %s\n", c.SnapshotHash, c.Hash)
		return nil
	case "commit-local":
		if len(cmd) != 3 {
			return fmt.Errorf("commit-local requires task ID and exact commit approval hash")
		}
		sha, e := s.CommitLocal(ctx, cmd[1], cmd[2])
		if e != nil {
			return e
		}
		fmt.Printf("Local commit: %s (not pushed)\n", sha)
		return nil
	case "process-plan":
		if len(cmd) < 3 || len(cmd) > 4 || len(cmd) == 4 && cmd[3] != "--review" {
			return fmt.Errorf("process-plan requires task ID, exact base commit SHA, optional --review")
		}
		p, e := s.ProcessPlan(ctx, cmd[1], cmd[2], len(cmd) == 4)
		if e != nil {
			return e
		}
		fmt.Printf("%s\nApproval hash: %s\n", p.Markdown, p.Hash)
		return nil
	case "run-process":
		if len(cmd) != 3 {
			return fmt.Errorf("run-process requires task ID and exact approved plan hash")
		}
		if e := s.RunProcess(ctx, cmd[1], cmd[2], filepath.Join(*data, "worktrees"), *timeout); e != nil {
			return e
		}
		fmt.Println("Execution completed; retained workspace, no automatic commit or push. View show-run.")
		return nil
	case "show-run":
		if len(cmd) != 2 {
			return fmt.Errorf("show-run requires task ID")
		}
		r, e := db.GetRun(ctx, cmd[1])
		if e != nil {
			return e
		}
		notice, e := db.Notice(ctx, cmd[1])
		if e != nil {
			return e
		}
		t, e := db.Get(ctx, cmd[1])
		if e != nil {
			return e
		}
		fmt.Printf("Run: %s\nState: %s\nGit: %s\nReview: %s\nNotification: %s\nWorkspace: %s\nBranch: %s\nExit: %v\nEvents: %d\nError: %s\n%s\n", r.RunID, r.State, t.GitState, t.ReviewState, notice, r.Workspace, r.Branch, r.ExitCode, r.EventCount, r.Error, r.Logs)
		return nil
	case "plan-export":
		if len(cmd) != 2 {
			return fmt.Errorf("plan-export requires task ID")
		}
		file, e := s.ExportPlan(ctx, cmd[1], *data)
		if e != nil {
			return e
		}
		fmt.Printf("Edit only the notes section of %s\nThen run plan-import %s.\n", file, cmd[1])
		return nil
	case "plan-import":
		if len(cmd) != 2 {
			return fmt.Errorf("plan-import requires task ID")
		}
		p, e := s.ImportPlan(ctx, cmd[1], *data)
		if e != nil {
			return e
		}
		fmt.Printf("%s\nNew approval hash: %s\n", p.Markdown, p.Hash)
		return nil
	case "recover-review":
		if len(cmd) != 3 {
			return fmt.Errorf("recover-review requires task ID and exact review ID from show-review")
		}
		if e := db.RecoverReview(ctx, cmd[1], cmd[2]); e != nil {
			return e
		}
		fmt.Println("Inactive review marked interrupted; new review approval required, no verdict or replay.")
		return nil
	case "recover":
		if len(cmd) != 3 {
			return fmt.Errorf("recover requires task ID and exact run ID from show-run")
		}
		if e := db.RecoverProcess(ctx, cmd[1], cmd[2]); e != nil {
			return e
		}
		fmt.Println("Inactive lease marked interrupted; no replay or workspace deletion.")
		return nil
	case "fixture-plan":
		if len(cmd) != 2 {
			return fmt.Errorf("fixture-plan requires task ID")
		}
		p, e := s.FixturePlan(ctx, cmd[1])
		if e != nil {
			return e
		}
		fmt.Printf("%s\nApproval hash: %s\n", p.Markdown, p.Hash)
		return nil
	case "approve":
		if len(cmd) != 3 {
			return fmt.Errorf("approve requires task ID and exact previewed plan hash")
		}
		p, e := db.Plan(ctx, cmd[1])
		if e != nil {
			return e
		}
		if p.Kind == "offline-process" {
			e = s.ApproveProcess(ctx, cmd[1], cmd[2])
		} else {
			e = s.ApproveFixture(ctx, cmd[1], cmd[2])
		}
		if e != nil {
			return e
		}
		fmt.Println("Plan approved and queued; nothing executed.")
		return nil
	case "run-fixture":
		if len(cmd) != 3 {
			return fmt.Errorf("run-fixture requires task ID and exact approved plan hash")
		}
		if e := s.RunFixture(ctx, cmd[1], cmd[2]); e != nil {
			return e
		}
		fmt.Println("Synthetic fixture completed; no actual agent invoked.")
		return nil
	case "issues":
		p, ok := cfg.Project(*project)
		if !ok || (p.Source != "github" && p.Source != "onedev" && p.Source != "tod") {
			return fmt.Errorf("issues requires -project for a configured GitHub or OneDev project")
		}
		page := 1
		if len(cmd) > 2 {
			return fmt.Errorf("issues accepts one optional page number")
		}
		if len(cmd) == 2 {
			page, err = strconv.Atoi(cmd[1])
			if err != nil {
				return err
			}
		}
		var rows []gh.Issue
		if p.Source == "github" {
			client, e := gh.New(os.Getenv("GITHUB_TOKEN"))
			if e != nil {
				return e
			}
			rows, e = client.Assigned(ctx, p.Repo, page)
			if e != nil {
				return e
			}
		} else {
			client, e := onedev.New(p.TodCommand, p.TodTrust)
			if e != nil {
				return e
			}
			issues, e := client.Assigned(ctx, p.Repo, page)
			if e != nil {
				return e
			}
			for _, issue := range issues {
				rows = append(rows, gh.Issue{Number: issue.Number, Title: issue.Title, State: issue.State, URL: issue.URL})
			}
		}
		clean := func(s string) string {
			return strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				}
				return r
			}, s)
		}
		for _, issue := range rows {
			fmt.Printf("#%d [%s] %s %s\n", issue.Number, clean(issue.State), clean(issue.Title), clean(issue.URL))
		}
		return nil
	case "tui":
		model := tui.NewWithRuntime(ctx, s, *data, *timeout)
		defer model.Close()
		_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
		return err
	case "list":
		if *project != "" {
			if _, ok := cfg.Project(*project); !ok {
				return fmt.Errorf("unknown project %q", *project)
			}
		}
		rows, e := db.List(ctx, *project)
		if e != nil {
			return e
		}
		for _, t := range rows {
			fmt.Printf("%s\t%s\t%s\tgit:%s\treview:%s\t%s\n", t.ID, t.ProjectID, t.State, t.GitState, t.ReviewState, t.Instruction)
		}
		return nil
	case "add":
		if *project == "" {
			return fmt.Errorf("add requires -project ID")
		}
		t, e := s.CreateDraft(ctx, *project, strings.Join(cmd[1:], " "))
		if e != nil {
			return e
		}
		fmt.Printf("%s draft (not dispatched)\n", t.ID)
		return nil
	default:
		return fmt.Errorf("unknown command %q; use help", cmd[0])
	}
}
