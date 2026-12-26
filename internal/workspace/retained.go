package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type Change struct {
	Path, Kind, Hash string
	Mode             uint32
}
type Snapshot struct {
	Base, Branch, Hash string
	Changes            []Change
}

// Reopen verifies a recorded worktree against the original repository's Git
// registry and metadata before any Git operation is allowed in the worktree.
func Reopen(ctx context.Context, root, path, branch, base string) (Worktree, error) {
	var ws Worktree
	if !filepath.IsAbs(path) || !strings.HasPrefix(branch, "shigoto/") || !shaPattern.MatchString(base) {
		return ws, errors.New("invalid retained workspace")
	}
	canon, err := filepath.EvalSymlinks(path)
	if err != nil || canon != path {
		return ws, errors.New("retained path changed")
	}
	if err = VerifyBase(ctx, root, base); err != nil {
		return ws, err
	}
	common, err := git(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return ws, err
	}
	common, err = filepath.EvalSymlinks(common)
	if err != nil {
		return ws, err
	}
	list, err := git(ctx, root, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return ws, err
	}
	matched := false
	for _, record := range strings.Split(list, "\x00\x00") {
		seen := map[string]string{}
		for _, line := range strings.Split(record, "\x00") {
			k, v, ok := strings.Cut(line, " ")
			if ok {
				seen[k] = v
			}
		}
		if seen["worktree"] == path && seen["branch"] == "refs/heads/"+branch && seen["HEAD"] == base {
			matched = true
		}
	}
	if !matched {
		return ws, errors.New("recorded retained branch/base not registered in project")
	}
	gitPath := filepath.Join(path, ".git")
	info, err := os.Lstat(gitPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return ws, errors.New("invalid worktree Git pointer")
	}
	pointer, err := os.ReadFile(gitPath)
	if err != nil {
		return ws, err
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(pointer)), "gitdir: ")
	if !ok {
		return ws, errors.New("invalid worktree metadata")
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(path, target)
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return ws, err
	}
	rel, err := filepath.Rel(filepath.Join(common, "worktrees"), target)
	if err != nil || rel == "." || rel == ".." || strings.Contains(rel, string(filepath.Separator)) {
		return ws, errors.New("unverified worktree metadata directory")
	}
	back, err := os.ReadFile(filepath.Join(target, "gitdir"))
	if err != nil || strings.TrimSpace(string(back)) != gitPath {
		return ws, errors.New("worktree metadata back-pointer mismatch")
	}
	return Worktree{Path: path, Branch: branch, BaseSHA: base, GitPointer: string(pointer)}, nil
}
func gitRaw(ctx context.Context, root string, input []byte, args ...string) ([]byte, error) {
	argv := append([]string{"-C", root, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(ctx, "/usr/bin/git", argv...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0"}
	if input != nil {
		cmd.Stdin = strings.NewReader(string(input))
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s failed: %w", args[0], err)
	}
	return out, nil
}
func securePath(root, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || filepath.Clean(rel) != rel || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".git" || strings.HasPrefix(rel, ".git/") {
		return "", errors.New("unsafe change path")
	}
	path := filepath.Join(root, rel)
	// Refuse symlinked ancestors: a changed link itself is hashed by target.
	parent := filepath.Dir(path)
	for parent != root {
		info, err := os.Lstat(parent)
		if err != nil {
			if !os.IsNotExist(err) {
				return "", err
			}
		} else if !info.IsDir() {
			return "", errors.New("unsafe symlinked change parent")
		}
		parent = filepath.Dir(parent)
	}
	return path, nil
}
func changeHash(root, rel string) (Change, error) {
	c := Change{Path: rel}
	path, err := securePath(root, rel)
	if err != nil {
		return c, err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		c.Kind = "deleted"
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.Mode = uint32(info.Mode().Perm() & 0100)
	h := sha256.New()
	if info.Mode()&os.ModeSymlink != 0 {
		c.Kind = "symlink"
		target, err := os.Readlink(path)
		if err != nil {
			return c, err
		}
		_, _ = io.WriteString(h, target)
	} else if info.Mode().IsRegular() {
		c.Kind = "file"
		if info.Size() > 64<<20 {
			return c, errors.New("changed file exceeds 64 MiB preview limit")
		}
		f, err := os.Open(path)
		if err != nil {
			return c, err
		}
		defer f.Close()
		n, err := io.Copy(h, io.LimitReader(f, 64<<20+1))
		if err != nil || n > 64<<20 {
			return c, errors.New("cannot hash bounded changed file")
		}
	} else {
		return c, errors.New("unsupported changed file type")
	}
	c.Hash = hex.EncodeToString(h.Sum(nil))
	return c, nil
}
func inspect(ctx context.Context, ws Worktree, allowStaged bool) (Snapshot, error) {
	result := Snapshot{Base: ws.BaseSHA, Branch: ws.Branch}
	if _, err := Status(ctx, ws); err != nil {
		return result, err
	}
	head, err := git(ctx, ws.Path, "rev-parse", "HEAD")
	if err != nil || head != ws.BaseSHA {
		return result, errors.New("retained HEAD changed")
	}
	raw, err := gitRaw(ctx, ws.Path, nil, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return result, err
	}
	records := strings.Split(string(raw), "\x00")
	seen := map[string]bool{}
	for _, record := range records {
		if record == "" {
			continue
		}
		if len(record) < 4 || record[2] != ' ' {
			return result, errors.New("invalid status record")
		}
		status, path := record[:2], record[3:]
		if strings.ContainsAny(status, "URC") || status == "DD" || status == "AA" || status == "!!" {
			return result, errors.New("unmerged/renamed/special changes require manual inspection")
		}
		if !allowStaged && status[0] != ' ' && status != "??" {
			return result, errors.New("existing staged changes require manual inspection")
		}
		if seen[path] {
			return result, errors.New("duplicate change path")
		}
		seen[path] = true
		if len(seen) > 5000 {
			return result, errors.New("too many changed files")
		}
		c, err := changeHash(ws.Path, path)
		if err != nil {
			return result, fmt.Errorf("inspect %q: %w", path, err)
		}
		result.Changes = append(result.Changes, c)
	}
	sort.Slice(result.Changes, func(i, j int) bool { return result.Changes[i].Path < result.Changes[j].Path })
	payload, err := json.Marshal([]any{result.Base, result.Branch, result.Changes})
	if err != nil {
		return result, err
	}
	hash := sha256.Sum256(payload)
	result.Hash = hex.EncodeToString(hash[:])
	return result, nil
}
func Inspect(ctx context.Context, ws Worktree) (Snapshot, error) { return inspect(ctx, ws, false) }

func commitSafePath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if base == ".env" || strings.HasPrefix(base, ".env.") && base != ".env.example" && base != ".env.sample" && base != ".env.template" {
		return false
	}
	for _, suffix := range []string{".pem", ".p12", ".pfx", ".key"} {
		if strings.HasSuffix(base, suffix) {
			return false
		}
	}
	return base != "id_rsa" && base != "id_ed25519" && base != "credentials.json"
}

// LocalCommit stages only the exact previewed paths, verifies their staged
// content and branch, then makes one local commit. It never pushes or merges.
func LocalCommit(ctx context.Context, ws Worktree, expected, message string) (string, error) {
	if strings.TrimSpace(message) == "" || len(message) > 2000 || strings.ContainsRune(message, 0) {
		return "", errors.New("invalid commit message")
	}
	snapshot, err := Inspect(ctx, ws)
	if err != nil {
		return "", err
	}
	if snapshot.Hash != expected || len(snapshot.Changes) == 0 {
		return "", errors.New("approved changes no longer match")
	}
	if err = refuseFilters(ctx, ws.Path); err != nil {
		return "", err
	}
	// Refuse an unset Git identity before touching the index.
	for _, key := range []string{"user.name", "user.email"} {
		v, e := git(ctx, ws.Path, "config", "--get", key)
		if e != nil || v == "" {
			return "", errors.New("set the repository-local Git author name/email before committing")
		}
	}
	var paths []string
	for _, c := range snapshot.Changes {
		if !commitSafePath(c.Path) {
			return "", fmt.Errorf("potential credential file %q; inspect manually", c.Path)
		}
		if c.Kind == "file" {
			f, e := os.Open(filepath.Join(ws.Path, c.Path))
			if e != nil {
				return "", e
			}
			b, e := io.ReadAll(io.LimitReader(f, 1<<20))
			f.Close()
			if e != nil {
				return "", e
			}
			if strings.Contains(string(b), "-----BEGIN PRIVATE KEY-----") || strings.Contains(string(b), "-----BEGIN RSA PRIVATE KEY-----") {
				return "", fmt.Errorf("potential secret in %q; inspect manually", c.Path)
			}
		}
		paths = append(paths, c.Path)
	}
	if _, err = gitRaw(ctx, ws.Path, []byte(strings.Join(paths, "\x00")+"\x00"), "--literal-pathspecs", "add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
		return "", err
	}
	after, err := inspect(ctx, ws, true)
	if err != nil || after.Hash != expected {
		return "", errors.New("staged preview mismatch; retained index needs manual review")
	}
	staged, err := gitRaw(ctx, ws.Path, nil, "diff", "--cached", "--name-only", "-z", "--no-renames", "HEAD")
	if err != nil {
		return "", err
	}
	candidates := strings.Split(strings.TrimSuffix(string(staged), "\x00"), "\x00")
	sort.Strings(candidates)
	if strings.Join(candidates, "\x00") != strings.Join(paths, "\x00") {
		return "", errors.New("staged paths mismatch; retained index needs manual review")
	}
	if _, err = gitRaw(ctx, ws.Path, nil, "diff", "--quiet", "--no-ext-diff", "--no-textconv"); err != nil {
		return "", errors.New("workspace changed after staging; retained index needs manual review")
	}
	// Materialize and verify the immutable Git tree, not just worktree bytes.
	// This rejects Git line-ending normalization or a concurrent index edit
	// that would otherwise change the exact reviewed blobs. Commit-tree then
	// creates the verified tree with one parent; compare-and-swap the retained
	// branch ref from the approved base so no divergent ref is overwritten.
	tree, err := git(ctx, ws.Path, "write-tree")
	if err != nil || !shaPattern.MatchString(tree) {
		return "", errors.New("cannot verify staged tree")
	}
	if err = verifyTree(ctx, ws, snapshot, tree); err != nil {
		return "", err
	}
	sha, err := git(ctx, ws.Path, "commit-tree", tree, "-p", ws.BaseSHA, "--no-gpg-sign", "-m", message)
	if err != nil || !shaPattern.MatchString(sha) || sha == ws.BaseSHA {
		return "", errors.New("cannot create approved local commit")
	}
	actualTree, err := git(ctx, ws.Path, "rev-parse", sha+"^{tree}")
	if err != nil || actualTree != tree {
		return "", errors.New("new commit tree mismatch")
	}
	parent, err := git(ctx, ws.Path, "rev-parse", sha+"^")
	if err != nil || parent != ws.BaseSHA {
		return "", errors.New("local commit parent mismatch")
	}
	if _, err = git(ctx, ws.Path, "update-ref", "refs/heads/"+ws.Branch, sha, ws.BaseSHA); err != nil {
		return "", errors.New("retained branch changed; verified commit object not applied")
	}
	observed, err := git(ctx, ws.Path, "rev-parse", "HEAD")
	if err != nil || observed != sha {
		return "", errors.New("local commit ref outcome unknown; inspect retained worktree")
	}
	return sha, nil
}

// ReviewPatch provides tracked changes as data; untracked files are named in
// the manifest and accessible only through the read-only workspace.
func ReviewPatch(ctx context.Context, ws Worktree, expected string) (string, error) {
	before, err := Inspect(ctx, ws)
	if err != nil || before.Hash != expected {
		return "", errors.New("review snapshot changed")
	}
	patch, err := gitRaw(ctx, ws.Path, nil, "diff", "--binary", "--no-ext-diff", "--no-textconv", "HEAD")
	if err != nil {
		return "", err
	}
	if len(patch) > 60*1024 {
		return "", errors.New("tracked patch exceeds offline review data limit; split task")
	}
	after, err := Inspect(ctx, ws)
	if err != nil || after.Hash != expected {
		return "", errors.New("review snapshot changed while reading patch")
	}
	return string(patch), nil
}

// verifyTree compares every staged tree path and blob against its immutable
// approval fingerprint. It never interprets paths as a shell or pathspec.
func verifyTree(ctx context.Context, ws Worktree, snapshot Snapshot, tree string) error {
	raw, err := gitRaw(ctx, ws.Path, nil, "diff-tree", "-r", "--no-commit-id", "--name-only", "-z", "--no-renames", snapshot.Base, tree)
	if err != nil {
		return err
	}
	paths := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	sort.Strings(paths)
	if len(paths) != len(snapshot.Changes) {
		return errors.New("staged tree has unapproved paths")
	}
	for i, change := range snapshot.Changes {
		if paths[i] != change.Path {
			return errors.New("staged tree has unapproved paths")
		}
		entry, err := gitRaw(ctx, ws.Path, nil, "--literal-pathspecs", "ls-tree", "-z", tree, "--", change.Path)
		if err != nil {
			return err
		}
		if change.Kind == "deleted" {
			if len(entry) != 0 {
				return errors.New("approved deletion missing from staged tree")
			}
			continue
		}
		meta, name, ok := strings.Cut(strings.TrimSuffix(string(entry), "\x00"), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || name != change.Path || fields[1] != "blob" || !shaPattern.MatchString(fields[2]) {
			return errors.New("staged blob metadata mismatch")
		}
		mode := "100644"
		if change.Kind == "symlink" {
			mode = "120000"
		} else if change.Mode != 0 {
			mode = "100755"
		}
		if fields[0] != mode {
			return errors.New("staged blob mode mismatch")
		}
		blob, err := gitRaw(ctx, ws.Path, nil, "cat-file", "blob", fields[2])
		if err != nil {
			return err
		}
		h := sha256.Sum256(blob)
		if hex.EncodeToString(h[:]) != change.Hash {
			return errors.New("staged blob differs from approved bytes (possible Git normalization); inspect manually")
		}
	}
	return nil
}
