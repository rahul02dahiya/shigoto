//go:build linux

package notify

import (
	"context"
	"os"
	"os/exec"
	"time"
)

// Send never includes source code, secrets, or supplied prompts in a toast.
func Send(ctx context.Context, enabled bool, state, gitState, reviewState string) string {
	return send(ctx, enabled, "/usr/bin/notify-send", state, gitState, reviewState)
}
func send(parent context.Context, enabled bool, command, state, gitState, reviewState string) string {
	if !enabled {
		return "disabled"
	}
	if info, err := os.Stat(command); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return "unavailable"
	}
	body := "Task finished."
	if state == "completed" && gitState == "uncommitted" {
		body = "Completed · uncommitted changes retained."
	}
	if reviewState == "pending" {
		body += " Independent review pending."
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, "--app-name=Shigoto", "Shigoto", body)
	env := []string{"PATH=/usr/bin:/bin", "LANG=C"}
	for _, key := range []string{"DISPLAY", "WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR"} {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	cmd.Env = env
	if err := cmd.Run(); err != nil {
		return "unavailable"
	}
	return "sent"
}
