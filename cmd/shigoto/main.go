package main

import (
	"context"
	"flag"
	"fmt"
	gh "github.com/rahul02dahiya/shigoto/internal/integrations/github"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	if err := flags.Parse(args); err != nil {
		return err
	}
	cmd := flags.Args()
	if len(cmd) == 0 {
		cmd = []string{"tui"}
	}
	if cmd[0] == "help" {
		fmt.Println("shigoto [-config path] [-data dir] [-project id] [tui|doctor|list|add instruction|fixture-plan ID|approve ID HASH|run-fixture ID HASH|issues [PAGE]]")
		return nil
	}
	cfg, err := config.Load(*path)
	if err != nil {
		return err
	}
	if cmd[0] == "doctor" {
		fmt.Printf("Config valid: %d projects, %d agents, %d modes; primary=%q\n", len(cfg.Main.Projects), len(cfg.Agents), len(cfg.Modes), cfg.Main.Primary)
		fmt.Println("Foundation build: fixture-only planning/approval; real agent execution disabled.")
		return nil
	}
	ctx := context.Background()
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
		if e := s.ApproveFixture(ctx, cmd[1], cmd[2]); e != nil {
			return e
		}
		fmt.Println("Fixture approved and queued; nothing executed.")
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
			fmt.Printf("%s\t%s\t%s\t%s\n", t.ID, t.ProjectID, t.State, t.Instruction)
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
