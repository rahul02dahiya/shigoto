//go:build linux

package app

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

const notesMarker = "\n\n## Editable plan notes (sent to the selected agent)\n\n"
const maxPlanFile = 256 * 1024
const maxNotes = 32 * 1024

func immutablePreview(p store.Plan) (string, error) {
	if p.Notes == "" {
		return p.Markdown, nil
	}
	suffix := notesMarker + p.Notes
	if !strings.HasSuffix(p.Markdown, suffix) {
		return "", errors.New("plan notes do not match bound Markdown")
	}
	return strings.TrimSuffix(p.Markdown, suffix), nil
}

func approvedInstruction(instruction string, p store.Plan) string {
	if p.Notes != "" {
		return instruction + "\n\nApproved plan notes:\n" + p.Notes
	}
	return instruction
}

func privateOwner(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0077 == 0
}

func privatePlanPath(data string, p store.Plan) (string, error) {
	id, err := hex.DecodeString(p.TaskID)
	if err != nil || len(id) != 16 {
		return "", errors.New("invalid task ID")
	}
	hash, err := hex.DecodeString(p.Hash)
	if err != nil || len(hash) != 32 {
		return "", errors.New("invalid plan hash")
	}
	dir, err := filepath.Abs(filepath.Join(data, "plans"))
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil || canonical != dir {
		return "", errors.New("plan export directory must not be symlinked")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || !privateOwner(info) {
		return "", errors.New("plan export directory must be private and owned by the current user (0700)")
	}
	// Ensure the application data root also protects the private directory entry
	// against other users replacing it.
	info, err = os.Lstat(filepath.Dir(dir))
	if err != nil || !info.IsDir() || !privateOwner(info) {
		return "", errors.New("application data directory must be private and owned by the current user")
	}
	return filepath.Join(dir, p.TaskID+"-"+p.Hash+".md"), nil
}

func editablePrefix(p store.Plan) (string, error) {
	preview, err := immutablePreview(p)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("<!-- Shigoto revision %s; edit ONLY the notes section below -->\n\n", p.Hash) + preview + notesMarker, nil
}

func (s Service) editablePlan(ctx context.Context, id string) (domain.Task, store.Plan, error) {
	t, err := s.Store.Get(ctx, id)
	if err != nil {
		return t, store.Plan{}, err
	}
	p, err := s.Store.Plan(ctx, id)
	if err != nil {
		return t, p, err
	}
	if t.State != domain.Ready || p.Approved {
		return t, p, errors.New("only unapproved ready plans can be edited")
	}
	switch p.Kind {
	case "fixture":
		_, err = s.checkPlan(ctx, id, p.Hash)
	case "offline-process":
		_, _, _, err = s.checkProcess(ctx, id, p.Hash)
	default:
		err = errors.New("unknown plan kind")
	}
	return t, p, err
}

// ExportPlan creates a new private file named by the current revision hash.
// It never overwrites an existing edit or follows a file symlink.
func (s Service) ExportPlan(ctx context.Context, id, data string) (string, error) {
	_, p, err := s.editablePlan(ctx, id)
	if err != nil {
		return "", err
	}
	path, err := privatePlanPath(data, p)
	if err != nil {
		return "", err
	}
	prefix, err := editablePrefix(p)
	if err != nil {
		return "", err
	}
	content := prefix + p.Notes
	if len(content) > maxPlanFile {
		return "", errors.New("plan file exceeds size limit")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return path, err
	}
	_, writeErr := f.WriteString(content)
	return path, errors.Join(writeErr, f.Close())
}

// ImportPlan reads only the current revision's privately exported file. The
// immutable preview, hash header and all execution scope fields must match.
// Additional notes are part of the new hash and require a fresh approval.
func (s Service) ImportPlan(ctx context.Context, id, data string) (store.Plan, error) {
	t, p, err := s.editablePlan(ctx, id)
	if err != nil {
		return p, err
	}
	path, err := privatePlanPath(data, p)
	if err != nil {
		return p, err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return p, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !privateOwner(info) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return p, errors.New("plan file must be a private regular file without hard links")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxPlanFile+1))
	if err != nil || len(b) > maxPlanFile {
		return p, errors.New("unable to read bounded plan file")
	}
	prefix, err := editablePrefix(p)
	if err != nil || !strings.HasPrefix(string(b), prefix) {
		return p, errors.New("immutable preview or revision header changed; edit only notes")
	}
	notes := strings.TrimPrefix(string(b), prefix)
	if len(notes) > maxNotes || !utf8.ValidString(notes) || strings.ContainsAny(notes, "\x00\x1b") {
		return p, errors.New("invalid plan notes")
	}
	for _, r := range notes {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return p, errors.New("plan notes contain unsupported control characters")
		}
	}
	if notes == p.Notes {
		return p, errors.New("plan notes unchanged")
	}
	preview, err := immutablePreview(p)
	if err != nil {
		return p, err
	}
	oldHash := p.Hash
	p.Markdown, p.Notes = preview, notes
	if notes != "" {
		p.Markdown += notesMarker + notes
	}
	if p.Kind == "fixture" {
		p.Hash, err = s.fixtureFingerprint(t, p.Markdown)
	} else {
		var sel processSelection
		sel, err = s.processSelection(t)
		if err == nil {
			p.Hash, err = processHash(t, p, sel)
		}
	}
	if err != nil {
		return p, err
	}
	return p, s.Store.RevisePlan(ctx, t, oldHash, p)
}
