package main

import (
 "context"
 "flag"
 "fmt"
 "os"
 "path/filepath"
 "strings"

 tea "github.com/charmbracelet/bubbletea"
 "github.com/rahul02dahiya/shigoto/internal/app"
 "github.com/rahul02dahiya/shigoto/internal/config"
 "github.com/rahul02dahiya/shigoto/internal/store"
 "github.com/rahul02dahiya/shigoto/internal/tui"
)
func main(){if err:=run(os.Args[1:]);err!=nil{fmt.Fprintln(os.Stderr,"shigoto:",err);os.Exit(1)}}
func run(args []string)error{
 flags:=flag.NewFlagSet("shigoto",flag.ContinueOnError)
 path:=flags.String("config",config.DefaultPath(),"trusted TOML config")
 data:=flags.String("data",config.DataDir(),"private local data directory")
 project:=flags.String("project","","project ID for add/list")
 if err:=flags.Parse(args);err!=nil{return err}
 cmd:=flags.Args();if len(cmd)==0{cmd=[]string{"tui"}}
 if cmd[0]=="help"{fmt.Println("shigoto [-config path] [-data dir] [-project id] [tui|doctor|list|add instruction]");return nil}
 cfg,err:=config.Load(*path);if err!=nil{return err}
 if cmd[0]=="doctor"{fmt.Printf("Config valid: %d projects, %d agents, %d modes; primary=%q\n",len(cfg.Main.Projects),len(cfg.Agents),len(cfg.Modes),cfg.Main.Primary);fmt.Println("Foundation build: agent execution, GitHub integration and approvals not implemented.");return nil}
 ctx:=context.Background()
 db,err:=store.Open(ctx,filepath.Join(*data,"shigoto.db"));if err!=nil{return err};defer db.Close()
 s:=app.Service{Config:cfg,Store:db};if err=s.RegisterProjects(ctx);err!=nil{return err}
 switch cmd[0]{
 case "tui":_,err=tea.NewProgram(tui.New(s),tea.WithAltScreen()).Run();return err
 case "list":
  if *project!=""{if _,ok:=cfg.Project(*project);!ok{return fmt.Errorf("unknown project %q",*project)}}
  rows,e:=db.List(ctx,*project);if e!=nil{return e}
  for _,t:=range rows{fmt.Printf("%s\t%s\t%s\t%s\n",t.ID,t.ProjectID,t.State,t.Instruction)}
  return nil
 case "add":
  if *project==""{return fmt.Errorf("add requires -project ID")}
  t,e:=s.CreateDraft(ctx,*project,strings.Join(cmd[1:]," "));if e!=nil{return e}
  fmt.Printf("%s draft (not dispatched)\n",t.ID);return nil
 default:return fmt.Errorf("unknown command %q; use help",cmd[0])
 }
}
