package main

import (
	"context"
	"flag"
	"fmt"
	gh "github.com/rahul02dahiya/shigoto/internal/integrations/github"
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
		fmt.Println("shigoto [-config path] [-data dir] [-project id] [tui|doctor|list|add instruction|fixture-plan ID|process-plan ID BASE_SHA [--review]|approve ID HASH|run-fixture ID HASH|run-process ID HASH|show-run ID|issues [PAGE]]")
		return nil
	}
	cfg, err := config.Load(*path)
	if err != nil {
		return err
	}
	if cmd[0] == "doctor" {
		fmt.Printf("Config valid: %d projects, %d agents, %d modes; primary=%q\n", len(cfg.Main.Projects), len(cfg.Agents), len(cfg.Modes), cfg.Main.Primary)
		fmt.Println("Foundation build: fixture and approved offline process CLI; networked provider execution disabled.")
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
		fmt.Println("Offline wrapper completed; retained workspace, no commit or push. View show-run.")
		return nil
	case "show-run":
		if len(cmd) != 2 {
			return fmt.Errorf("show-run requires task ID")
		}
		r, e := db.GetRun(ctx, cmd[1])
		if e != nil {
			return e
		}
		fmt.Printf("Run: %s\nState: %s\nWorkspace: %s\nBranch: %s\nExit: %v\nEvents: %d\nError: %s\n%s\n", r.RunID, r.State, r.Workspace, r.Branch, r.ExitCode, r.EventCount, r.Error, r.Logs)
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
		if !ok || p.Source != "github" {
			return fmt.Errorf("issues requires -project for a configured GitHub project")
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
		client, e := gh.New(os.Getenv("GITHUB_TOKEN"))
		if e != nil {
			return e
		}
		rows, e := client.Assigned(ctx, p.Repo, page)
		if e != nil {
			return e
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
		_, err = tea.NewProgram(tui.New(s), tea.WithAltScreen()).Run()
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
