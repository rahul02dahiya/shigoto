// Package agents validates the provider-neutral process protocol. Actual
// provider dispatch remains disabled until the configured sandbox is verified.
package agents

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
)

type ReviewContext struct {
	BaseSHA      string `json:"baseSha"`
	SnapshotHash string `json:"snapshotHash"`
	Manifest     string `json:"manifest"`
	Patch        string `json:"trackedPatch"`
}
type Request struct {
	Review           *ReviewContext `json:"review,omitempty"`
	SchemaVersion    int            `json:"schemaVersion"`
	RunID            string         `json:"runId"`
	ProjectID        string         `json:"projectId"`
	TaskID           string         `json:"taskId"`
	Workspace        string         `json:"workspace"`
	Prompt           string         `json:"prompt"`
	ApprovedPlanHash string         `json:"approvedPlanHash"`
	ModeID           string         `json:"modeId"`
	ModelID          string         `json:"modelId"`
	Effort           string         `json:"effort"`
	AllowedTools     []string       `json:"allowedTools"`
}
type Event struct {
	V       int             `json:"v"`
	RunID   string          `json:"runId"`
	Seq     uint64          `json:"seq"`
	Type    string          `json:"type"`
	TS      time.Time       `json:"ts"`
	Payload json.RawMessage `json:"payload"`
}

var kinds = map[string]bool{"started": true, "log": true, "progress": true, "question": true, "artifact": true, "test_result": true, "tool_request": true, "completed": true, "failed": true, "usage": true}

const MaxLine = 64 * 1024
const MaxEvents = 10000

// Parse validates monotonic event sequence, ID, schema, type and bounded input.
// Tool requests remain data: this package never dispatches them. A terminal
// event is necessary but callers must also verify process exit/test evidence.
func Parse(r io.Reader, runID string, emit func(Event) error) error {
	if runID == "" || emit == nil {
		return errors.New("run ID and event handler required")
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), MaxLine)
	var seq uint64
	terminal := false
	for sc.Scan() {
		if terminal {
			return errors.New("event after terminal event")
		}
		if seq >= MaxEvents {
			return errors.New("event count exceeds limit")
		}
		var event Event
		d := json.NewDecoder(strings.NewReader(sc.Text()))
		d.DisallowUnknownFields()
		if err := d.Decode(&event); err != nil {
			return fmt.Errorf("malformed event at seq %d", seq+1)
		}
		var trailing any
		if d.Decode(&trailing) != io.EOF {
			return errors.New("trailing event data")
		}
		if event.V != 1 || event.RunID != runID || event.Seq != seq+1 || event.TS.IsZero() || !kinds[event.Type] || len(event.Payload) == 0 {
			return fmt.Errorf("invalid protocol event at seq %d", seq+1)
		}
		if seq == 0 && event.Type != "started" {
			return errors.New("first event must be started")
		}
		seq++
		terminal = event.Type == "completed" || event.Type == "failed"
		if err := emit(event); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return errors.New("protocol line exceeds limit or read failed")
	}
	if !terminal {
		return errors.New("missing terminal event")
	}
	return nil
}

// SafeLog is intentionally conservative: sanitize controls and replace each
// known secret value, not variable names. Untrusted payloads aren't logged raw.
func SafeLog(value string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			value = strings.ReplaceAll(value, secret, "[REDACTED]")
		}
	}
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, value)
	if len(value) > MaxLine {
		value = value[:MaxLine]
	}
	return value
}
