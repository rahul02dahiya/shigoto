//go:build linux

package agents

import (
	"context"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeProviderResponses(t *testing.T) {
	cases := []struct{ provider, response string }{
		{"codex", `{"type":"item.completed","item":{"type":"agent_message","text":"hello"}}
{"type":"turn.completed"}`},
		{"claude", `{"type":"result","subtype":"success","is_error":false,"result":"hello"}`},
		{"gemini", `{"response":"hello","stats":{}}`},
	}
	for _, c := range cases {
		t.Run(c.provider, func(t *testing.T) {
			a := config.Agent{Adapter: "native-cli-v1", Provider: c.provider, AuthMode: "session", NativeTrust: true}
			args, err := NativeArgs(a, true)
			if err != nil || strings.Contains(strings.Join(args, " "), "dangerously") {
				t.Fatal(args, err)
			}
			path := filepath.Join(t.TempDir(), "fixture")
			script := "#!/bin/sh\ncat >/dev/null\ncat <<'EOF'\n" + c.response + "\nEOF\n"
			if err = os.WriteFile(path, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			r, err := RunNative(context.Background(), a, path, t.TempDir(), "prompt", true, time.Second)
			if err != nil || r.Terminal != "completed" || r.Logs != "hello" {
				t.Fatalf("%+v %v", r, err)
			}
		})
	}
	for _, p := range []string{"codex", "claude", "gemini"} {
		if _, err := parseNative(p, []byte("{}")); err == nil {
			t.Fatal("false success", p)
		}
	}
}
func TestNativeAuthenticationAndOptIn(t *testing.T) {
	a := config.Agent{Adapter: "native-cli-v1", Provider: "claude", AuthMode: "api_key", NativeTrust: true}
	t.Setenv("ANTHROPIC_API_KEY", "fixture-secret-value")
	t.Setenv("OPENAI_API_KEY", "unrelated-fixture")
	env, secret, err := nativeEnv(a)
	if err != nil || len(secret) != 1 || strings.Contains(strings.Join(env, " "), "unrelated-fixture") {
		t.Fatal("credential scope")
	}
	a.AuthMode = "session"
	env, secret, err = nativeEnv(a)
	if err != nil || len(secret) != 0 || strings.Contains(strings.Join(env, " "), "fixture-secret-value") {
		t.Fatal("session credential leaked")
	}
	a.NativeTrust = false
	if _, err = NativeArgs(a, false); err == nil {
		t.Fatal("untrusted native accepted")
	}
}

func TestCodexInvocationKey(t *testing.T) {
	a := config.Agent{Adapter: "native-cli-v1", Provider: "codex", AuthMode: "api_key", NativeTrust: true}
	t.Setenv("CODEX_API_KEY", "codex-fixture-value")
	t.Setenv("OPENAI_API_KEY", "openai-fixture-value")
	t.Setenv("ANTHROPIC_API_KEY", "unrelated-fixture-value")
	check := func(want string) {
		t.Helper()
		env, secret, err := nativeEnv(a)
		joined := strings.Join(env, "\n")
		if err != nil || len(secret) != 1 || secret[0] != want ||
			!strings.Contains(joined, "CODEX_API_KEY="+want) ||
			strings.Contains(joined, "OPENAI_API_KEY=") ||
			strings.Contains(joined, "ANTHROPIC_API_KEY=") {
			t.Fatal("incorrect scoped Codex invocation key")
		}
	}
	check("codex-fixture-value")
	t.Setenv("CODEX_API_KEY", "")
	check("openai-fixture-value")
	t.Setenv("OPENAI_API_KEY", "")
	if _, _, err := nativeEnv(a); err == nil {
		t.Fatal("missing credential accepted")
	}
	t.Setenv("CODEX_API_KEY", "codex-fixture-value")
	t.Setenv("OPENAI_API_KEY", "openai-fixture-value")
	a.AuthMode = "session"
	env, secret, err := nativeEnv(a)
	joined := strings.Join(env, "\n")
	if err != nil || len(secret) != 0 || strings.Contains(joined, "API_KEY=") {
		t.Fatal("session credential leaked")
	}
}
