package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(f, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("mode.toml", "schema_version=1\nid='plan'\nlabel='Plan'\n")
	write("agent.toml", "schema_version=1\nid='fake'\nenabled=true\nadapter='fake'\nsupported_modes=['plan']\n")
	main := "schema_version=1\nagent_files=['agent.toml']\nmode_files=['mode.toml']\nmax_parallel=2\nmax_per_project=1\n[[projects]]\nid='p'\nroot=" + quote(dir) + "\nsource='local'\n"
	write("config.toml", main)
	c, err := Load(filepath.Join(dir, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Main.Primary != "fake" || !c.Compatible("fake", "plan") {
		t.Fatalf("%+v", c)
	}
	write("config.toml", strings.Replace(main, "schema_version=1", "schema_version=1\nunknown_field=true", 1))
	if _, err = Load(filepath.Join(dir, "config.toml")); err == nil {
		t.Fatal("unknown field accepted")
	}
}
func quote(s string) string { return "'" + s + "'" }

func TestOneDevProject(t *testing.T) {
	dir := t.TempDir()
	command := filepath.Join(dir, "tod")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nexit 0"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	main := "schema_version=1\nmax_parallel=1\nmax_per_project=1\n[[projects]]\nid='p'\nroot=" + quote(dir) + "\nsource='onedev'\nrepo='team/project'\ntod_command=" + quote(command) + "\ntod_trust=true\n"
	for _, content := range []string{main, strings.Replace(main, "source='onedev'", "source='tod'", 1)} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, invalid := range []string{
		strings.Replace(main, "tod_trust=true", "tod_trust=false", 1),
		strings.Replace(main, "team/project", "../project", 1),
		strings.Replace(main, quote(command), "'tod'", 1),
		strings.Replace(main, "source='onedev'", "source='local'", 1),
	} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatal("invalid tod config accepted")
		}
	}
}
