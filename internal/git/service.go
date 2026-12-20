// Package git provides Git repository operations and synchronization management.
package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"yanta/internal/logger"
)

type Service struct {
	configuredRepos sync.Map
	sshCommandRepos sync.Map
}

const maxGitOutputChars = 4000

func NewService() *Service {
	return &Service{}
}

func (s *Service) validateRepoPath(path string) error {
	if path == "" {
		return fmt.Errorf("repository path is empty")
	}

	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return fmt.Errorf("repository path does not exist: %s", path)
	}
	if err != nil {
		return fmt.Errorf("cannot access repository path %q: %w", path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("repository path is not a directory: %s", path)
	}

	return nil
}

var inheritedRepoEnv = []string{
	"GIT_DIR=",
	"GIT_WORK_TREE=",
	"GIT_INDEX_FILE=",
	"GIT_OBJECT_DIRECTORY=",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES=",
	"GIT_COMMON_DIR=",
	"GIT_NAMESPACE=",
	"GIT_CEILING_DIRECTORIES=",
	"GIT_DISCOVERY_ACROSS_FILESYSTEM=",
	"GIT_PREFIX=",
}

func (s *Service) newGitCmd(ctx context.Context, repoPath string, args ...string) *exec.Cmd {
	cmd := s.baseGitCmd(ctx, repoPath, args...)
	env := os.Environ()
	if !hasEnvKey(env, "GIT_SSH_COMMAND") && !hasEnvKey(env, "GIT_SSH") && !s.repoHasSSHCommand(ctx, repoPath) {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return cmd
}

// repoHasSSHCommand reports whether core.sshCommand is configured for repoPath
// (any scope). Cached per path so each git call does not spawn a lookup.
func (s *Service) repoHasSSHCommand(ctx context.Context, repoPath string) bool {
	key := filepath.Clean(repoPath)
	if v, ok := s.sshCommandRepos.Load(key); ok {
		return v.(bool)
	}
	out, err := s.baseGitCmd(ctx, repoPath, "config", "--get", "core.sshCommand").Output()
	has := err == nil && strings.TrimSpace(string(out)) != ""
	s.sshCommandRepos.Store(key, has)
	return has
}

func (s *Service) baseGitCmd(ctx context.Context, repoPath string, args ...string) *exec.Cmd {
	fullArgs := append([]string{"-C", repoPath}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Dir = repoPath
	hideConsoleWindow(cmd)

	env := append([]string{}, os.Environ()...)
	filteredEnv := make([]string, 0, len(env)+8)
	for _, e := range env {
		// Drop inherited git-config and locale overrides so ours win below, and
		// repository redirection so every command targets repoPath.
		if strings.HasPrefix(e, "GIT_CONFIG_") ||
			strings.HasPrefix(e, "LC_ALL=") ||
			strings.HasPrefix(e, "LANG=") ||
			strings.HasPrefix(e, "LANGUAGE=") ||
			slices.ContainsFunc(inheritedRepoEnv, func(p string) bool { return strings.HasPrefix(e, p) }) {
			continue
		}
		filteredEnv = append(filteredEnv, e)
	}

	// Force a stable C locale. Almost all control flow below keys on matching
	// English git output ("CONFLICT", "non-fast-forward", "nothing to commit",
	// …); on a non-English OS locale git localizes those strings and the
	// matching silently fails — which for PullRebase means a conflict goes
	// undetected and the rebase is never aborted (data loss). Non-negotiable.
	filteredEnv = append(filteredEnv, "LC_ALL=C", "LANG=C")

	// This is a hidden-console GUI: never let git block on an interactive
	// credential or passphrase prompt. Fail fast instead of hanging until the
	// context deadline SIGKILLs git (which would leave a stale index.lock).
	filteredEnv = append(filteredEnv, "GIT_TERMINAL_PROMPT=0")

	// core.quotePath=false so non-ASCII/emoji note filenames come back
	// unescaped in status/porcelain output.
	filteredEnv = append(filteredEnv,
		"GIT_CONFIG_COUNT=3",
		"GIT_CONFIG_KEY_0=core.autocrlf",
		"GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=core.safecrlf",
		"GIT_CONFIG_VALUE_1=false",
		"GIT_CONFIG_KEY_2=core.quotePath",
		"GIT_CONFIG_VALUE_2=false",
	)
	cmd.Env = filteredEnv

	// Cancel the process gracefully on context expiry so git can remove its
	// own lockfiles before dying (default is an immediate SIGKILL, which
	// strands .git/index.lock and wedges every future operation).
	setGracefulCancel(cmd)

	return cmd
}

// hasEnvKey reports whether env already defines KEY (as "KEY=..."). Windows
// env keys are case-insensitive.
func hasEnvKey(env []string, key string) bool {
	for _, e := range env {
		k, _, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		if k == key || (runtime.GOOS == "windows" && strings.EqualFold(k, key)) {
			return true
		}
	}
	return false
}

// validateRefArg rejects a remote or branch that git would parse as an option.
func validateRefArg(kind, v string) error {
	if strings.HasPrefix(v, "-") {
		return fmt.Errorf("invalid git %s %q: must not start with '-'", kind, v)
	}
	return nil
}

func validateRemoteBranch(remote, branch string) error {
	if err := validateRefArg("remote", remote); err != nil {
		return err
	}
	return validateRefArg("branch", branch)
}

type Status struct {
	Clean      bool
	Modified   []string
	Untracked  []string
	Staged     []string
	Deleted    []string
	Renamed    []string
	Conflicted []string
}

// CheckInstalled runs `git --version` rather than a PATH lookup, so a stub that
// cannot run (the macOS Command Line Tools shim) reports not installed.
func (s *Service) CheckInstalled() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--version")
	hideConsoleWindow(cmd)
	if err := cmd.Run(); err != nil {
		return false, nil
	}
	return true, nil
}

func (s *Service) IsRepository(path string) (bool, error) {
	gitDir := filepath.Join(path, ".git")
	info, err := os.Stat(gitDir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking .git directory: %w", err)
	}
	// A normal repo has a .git directory; a linked worktree or submodule has a
	// .git file that points at the real git dir. Accept both.
	return info.IsDir() || info.Mode().IsRegular(), nil
}

func (s *Service) Init(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "init")

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git init timed out after 30s")
		}
		return fmt.Errorf("git init failed: %w: %s", err, stderr.String())
	}

	s.ensureLFConfig(ctx, path)
	return nil
}

func (s *Service) CreateGitIgnore(path string, patterns []string) error {
	gitignorePath := filepath.Join(path, ".gitignore")

	content := "# YANTA - Auto-generated .gitignore\n\n"
	for _, pattern := range patterns {
		content += pattern + "\n"
	}

	if err := os.WriteFile(gitignorePath, []byte(content), 0644); err != nil {
		return fmt.Errorf("writing .gitignore: %w", err)
	}

	return nil
}

// UntrackLocalJunk removes from the index only the machine-local files YANTA
// itself used to commit (LocalJunkPathspecs), staging the removals, and reports
// how many. It never touches user files, so a reused repo keeps its README,
// docs and anything else outside the vault. No-op on an already-clean repo.
func (s *Service) UntrackLocalJunk(ctx context.Context, path string) (int, error) {
	if err := s.validateRepoPath(path); err != nil {
		return 0, fmt.Errorf("git untrack: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// NUL-delimited so odd paths survive verbatim.
	lsArgs := append([]string{"ls-files", "-z", "--"}, LocalJunkPathspecs...)
	ls := s.newGitCmd(ctx, path, lsArgs...)
	var lsOut, lsErr bytes.Buffer
	ls.Stdout = &lsOut
	ls.Stderr = &lsErr
	if err := ls.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return 0, fmt.Errorf("git ls-files timed out after 30s")
		}
		return 0, fmt.Errorf("git ls-files failed: %w: %s", err, strings.TrimSpace(lsErr.String()))
	}

	payload := lsOut.Bytes()
	if len(bytes.Trim(payload, "\x00")) == 0 {
		return 0, nil
	}
	count := bytes.Count(payload, []byte{0})

	// Index-only removal (on-disk copies stay); paths via stdin to dodge
	// arg-length limits and re-quoting.
	rm := s.newGitCmd(ctx, path, "rm", "--cached", "-r", "-q", "--ignore-unmatch",
		"--pathspec-from-file=-", "--pathspec-file-nul")
	rm.Stdin = bytes.NewReader(payload)
	var rmErr bytes.Buffer
	rm.Stderr = &rmErr
	if err := rm.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return 0, fmt.Errorf("git rm --cached timed out after 30s")
		}
		return 0, fmt.Errorf("git rm --cached failed: %w: %s", err, strings.TrimSpace(rmErr.String()))
	}
	return count, nil
}

// SelfHeal untracks the known machine-local junk list, never user files. Safe
// before every sync, no-op once healthy, and non-fatal — callers log and
// continue.
func (s *Service) SelfHeal(ctx context.Context, path string) error {
	n, err := s.UntrackLocalJunk(ctx, path)
	if err != nil {
		return err
	}
	if n > 0 {
		logger.WithField("count", n).Info("git self-heal: untracked machine-local files")
	}
	return nil
}

// SyncPaths is the allowlist of repository-relative paths YANTA syncs to the
// remote: the notes vault and the repo's own .gitignore. Everything else in the
// data directory — the database, local backups (.backups/), and WebView/OS
// runtime files — is machine-local and must never be committed. Sync stages
// these paths explicitly (via Add) instead of `git add -A`, so a stray,
// non-ignored file can never leak into a commit.
var SyncPaths = []string{"vault", ".gitignore"}

// LocalJunkPathspecs are the machine-local files YANTA itself used to commit,
// anchored at the repo root. They mirror the .gitignore written by migration
// plus the legacy backups/ dir.
var LocalJunkPathspecs = []string{
	":(glob)yanta.db*",
	":(glob)backups/**",
	":(glob).backups/**",
	":(glob)*.marker",
	":(glob)**/.DS_Store",
	":(glob)**/Thumbs.db",
	":(glob)**/desktop.ini",
	":(glob)EBWebView/**",
	":(glob)*.log",
}

// Add stages all changes (creations, modifications, and deletions) within the
// given repository-relative pathspecs — i.e. `git add -A -- <pathspecs>`.
// Prefer this over AddAll for anything that syncs to a remote so stray files
// elsewhere in the data directory are never staged.
func (s *Service) Add(ctx context.Context, path string, pathspecs ...string) error {
	if len(pathspecs) == 0 {
		return fmt.Errorf("git add: no paths specified")
	}

	err := s.runAdd(ctx, path, append([]string{"-A", "--"}, pathspecs...)...)
	if err == nil || !isPathspecNoMatch(err) {
		return err
	}

	// At least one pathspec matched nothing (e.g. a repo without a .gitignore
	// yet). git add is atomic, so nothing was staged — retry each pathspec on
	// its own and tolerate the ones that match nothing, so a single missing
	// optional path never blocks syncing the rest.
	var firstErr error
	for _, spec := range pathspecs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			if firstErr != nil {
				return firstErr
			}
			return ctxErr
		}
		e := s.runAdd(ctx, path, "-A", "--", spec)
		if e == nil || isPathspecNoMatch(e) {
			continue
		}
		if firstErr == nil {
			firstErr = e
		}
	}
	return firstErr
}

func isPathspecNoMatch(err error) bool {
	return err != nil && strings.Contains(err.Error(), "did not match any files")
}

// AddAll stages every change in the working tree (`git add -A`). Prefer Add with
// an explicit allowlist for sync; AddAll remains for tooling and tests that
// intentionally want the whole tree.
func (s *Service) AddAll(ctx context.Context, path string) error {
	return s.runAdd(ctx, path, "-A")
}

func (s *Service) runAdd(ctx context.Context, path string, args ...string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	logger.WithFields(map[string]any{"path": path, "args": args}).Debug("git add: staging")

	cmd := s.newGitCmd(ctx, path, append([]string{"add"}, args...)...)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git add timed out after 30s")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		return fmt.Errorf("git add failed (exit status %d):\n%s", cmd.ProcessState.ExitCode(), boundOutput(output))
	}

	stdoutStr := strings.TrimSpace(stdout.String())
	stderrStr := strings.TrimSpace(stderr.String())
	if stdoutStr != "" || stderrStr != "" {
		logger.WithFields(map[string]any{
			"stdout": stdoutStr,
			"stderr": stderrStr,
		}).Debug("git add output")
	}

	return nil
}

func (s *Service) Commit(ctx context.Context, path, message string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}
	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "commit", "-m", message)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git commit timed out after 30s")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		if output != "" {
			logger.Debugf("git commit output (error):\n%s", boundOutput(output))
		}
		if strings.Contains(output, "nothing to commit") ||
			strings.Contains(output, "nothing added to commit") ||
			strings.Contains(output, "no changes added to commit") {
			return fmt.Errorf("nothing to commit")
		}
		if strings.Contains(output, "Author identity unknown") || strings.Contains(output, "Please tell me who you are") {
			return fmt.Errorf("GIT_IDENTITY_NOT_CONFIGURED:\nGit identity not configured.\n\nYou need to configure your git identity before using git sync.\n\nRun these commands in your terminal:\n\n  git config --global user.name \"Your Name\"\n  git config --global user.email \"your.email@example.com\"")
		}
		return fmt.Errorf("git commit failed (exit status %d):\n%s", cmd.ProcessState.ExitCode(), boundOutput(output))
	}

	logger.Debugf("git commit output:\n%s\n%s", stdout.String(), stderr.String())
	return nil
}

func (s *Service) SetRemote(ctx context.Context, path, name, url string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git remote: %w", err)
	}
	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "remote", "add", name, url)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git remote add timed out")
		}
		errMsg := stderr.String()
		if strings.Contains(errMsg, "already exists") {
			cmd = s.newGitCmd(ctx, path, "remote", "set-url", name, url)
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("git remote set-url failed: %w: %s", err, stderr.String())
			}
			return nil
		}
		return fmt.Errorf("git remote add failed: %w: %s", err, errMsg)
	}

	return nil
}

// ErrNonFastForward signals that `git push` was rejected because the remote
// branch has diverged (remote is ahead). Callers can use errors.Is to detect
// this and trigger a pull-rebase + retry.
var ErrNonFastForward = fmt.Errorf("non-fast-forward: remote branch is ahead")

func (s *Service) Push(ctx context.Context, path, remote, branch string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git push: %w", err)
	}
	if err := validateRemoteBranch(remote, branch); err != nil {
		return fmt.Errorf("git push: %w", err)
	}
	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "push", remote, branch)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git push timed out after 30s\n\nThis usually means:\n- Network connectivity issues\n- Authentication required (SSH key or credentials)\n- Remote repository is unreachable\n\nCheck your git configuration and network connection")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		if isNonFastForwardOutput(output) {
			return fmt.Errorf("%w\n%s", ErrNonFastForward, boundOutput(output))
		}
		return fmt.Errorf("git push failed (exit status %d):\n%s", cmd.ProcessState.ExitCode(), boundOutput(output))
	}

	logger.Debugf("git push output:\n%s\n%s", stdout.String(), stderr.String())
	return nil
}

func isNonFastForwardOutput(output string) bool {
	return strings.Contains(output, "non-fast-forward") ||
		strings.Contains(output, "fetch first") ||
		(strings.Contains(output, "rejected") && strings.Contains(output, "tip of your current branch is behind"))
}

// PullRebase runs `git pull --rebase remote branch`. Returns a descriptive
// error on conflicts or unrelated histories. On any failure (conflict, timeout,
// a killed git) an in-progress rebase is aborted so the repo is never left
// half-rebased.
func (s *Service) PullRebase(ctx context.Context, path, remote, branch string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git pull --rebase: %w", err)
	}
	if err := validateRemoteBranch(remote, branch); err != nil {
		return fmt.Errorf("git pull --rebase: %w", err)
	}
	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "pull", "--rebase", remote, branch)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if s.InProgressOperation(path) == "rebase" {
			s.abortRebase(path)
		}
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git pull --rebase timed out after 60s; the rebase was aborted")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())

		if strings.Contains(output, "CONFLICT") || strings.Contains(output, "could not apply") {
			return fmt.Errorf("REBASE_CONFLICT:\nRebase conflicts detected. Rebase was aborted; your working tree is unchanged.\n\n%s\n\nResolve by pulling manually:\n1. 'git pull --rebase' in the data directory\n2. Edit conflicted files (look for <<<<<<<, =======, >>>>>>>)\n3. 'git add <file>' then 'git rebase --continue'", boundOutput(output))
		}
		if strings.Contains(output, "refusing to merge unrelated histories") {
			return fmt.Errorf("UNRELATED_HISTORIES:\nRepositories have unrelated commit histories.\n\n%s", boundOutput(output))
		}
		return fmt.Errorf("git pull --rebase failed (exit status %d):\n%s", cmd.ProcessState.ExitCode(), boundOutput(output))
	}

	logger.Debugf("git pull --rebase output:\n%s", boundOutput(strings.TrimSpace(stdout.String()+"\n"+stderr.String())))
	return nil
}

func (s *Service) Fetch(ctx context.Context, path, remote string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git fetch: %w", err)
	}
	if err := validateRefArg("remote", remote); err != nil {
		return fmt.Errorf("git fetch: %w", err)
	}

	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	logger.WithFields(map[string]any{
		"path":   path,
		"remote": remote,
	}).Debug("git fetch: fetching from remote")

	cmd := s.newGitCmd(ctx, path, "fetch", remote)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git fetch timed out after 30s\n\nThis usually means:\n- Network connectivity issues\n- Authentication required (SSH key or credentials)\n- Remote repository is unreachable")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		return fmt.Errorf("git fetch failed (exit status %d):\n%s", cmd.ProcessState.ExitCode(), boundOutput(output))
	}

	logger.Debug("git fetch completed")
	return nil
}

func (s *Service) HasRemote(ctx context.Context, path, remote string) (bool, error) {
	if err := s.validateRepoPath(path); err != nil {
		return false, fmt.Errorf("git remote: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "remote", "get-url", remote)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 2 {
			return false, nil
		}
		if strings.Contains(stderr.String(), "No such remote") {
			return false, nil
		}
		return false, fmt.Errorf("git remote get-url failed: %w", err)
	}

	return true, nil
}

func (s *Service) GetCurrentBranch(ctx context.Context, path string) (string, error) {
	if err := s.validateRepoPath(path); err != nil {
		return "", fmt.Errorf("git branch: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "rev-parse", "--abbrev-ref", "HEAD")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git rev-parse failed: %w: %s", err, stderr.String())
	}

	return strings.TrimSpace(stdout.String()), nil
}

func (s *Service) GetBranches(ctx context.Context, path string) ([]string, error) {
	if err := s.validateRepoPath(path); err != nil {
		return nil, fmt.Errorf("git branch: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "branch", "--format=%(refname:short)")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git branch failed: %w: %s", err, stderr.String())
	}

	output := strings.TrimSpace(stdout.String())
	if output == "" {
		return []string{}, nil
	}

	branches := strings.Split(output, "\n")
	result := make([]string, 0, len(branches))
	for _, branch := range branches {
		branch = strings.TrimSpace(branch)
		if branch != "" {
			result = append(result, branch)
		}
	}

	return result, nil
}

func (s *Service) GetLastCommitHash(ctx context.Context, path string) (string, error) {
	if err := s.validateRepoPath(path); err != nil {
		return "", fmt.Errorf("git log: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "rev-parse", "--short", "HEAD")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		stderrStr := stderr.String()
		// Return empty string if there are no commits yet
		if strings.Contains(stderrStr, "unknown revision") || strings.Contains(stderrStr, "Needed a single revision") {
			return "", nil
		}
		return "", fmt.Errorf("git rev-parse failed: %w: %s", err, stderrStr)
	}

	return strings.TrimSpace(stdout.String()), nil
}

type DiffEntry struct {
	Status  string
	Path    string
	OldPath string
}

var commitIDPattern = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

func (s *Service) GetDiffNameStatus(ctx context.Context, repoPath, from, to string) ([]DiffEntry, error) {
	if err := s.validateRepoPath(repoPath); err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	for _, ref := range []string{from, to} {
		if !commitIDPattern.MatchString(ref) {
			return nil, fmt.Errorf("git diff: invalid commit id %q", ref)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, repoPath, "diff", "--name-status", from+".."+to)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git diff --name-status: %w: %s", err, stderr.String())
	}

	var entries []DiffEntry
	for _, line := range strings.Split(stdout.String(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		status := parts[0]
		statusCode := status
		if len(status) > 1 && (status[0] == 'R' || status[0] == 'C') {
			statusCode = status[:1]
		}
		switch statusCode {
		case "R", "C":
			if len(parts) >= 3 {
				entries = append(entries, DiffEntry{Status: statusCode, OldPath: parts[1], Path: parts[2]})
			}
		default:
			entries = append(entries, DiffEntry{Status: statusCode, Path: parts[1]})
		}
	}
	return entries, nil
}

func (s *Service) Pull(ctx context.Context, path, remote, branch string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git pull: %w", err)
	}
	if err := validateRemoteBranch(remote, branch); err != nil {
		return fmt.Errorf("git pull: %w", err)
	}
	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "pull", remote, branch)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if s.InProgressOperation(path) == "merge" {
			s.abortMerge(path)
		}
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git pull timed out after 30s\n\nThis usually means:\n- Network connectivity issues\n- Authentication required (SSH key or credentials)\n- Remote repository is unreachable\n\nCheck your git configuration and network connection")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())

		if strings.Contains(output, "CONFLICT") {
			return fmt.Errorf("MERGE_CONFLICT:\nMerge conflicts detected. The merge was aborted and your files were left untouched.\n\n%s\n\nResolve by pulling manually and reconciling the two versions.", boundOutput(output))
		}

		if strings.Contains(output, "divergent branches") || strings.Contains(output, "have diverged") {
			return fmt.Errorf("DIVERGED_BRANCHES:\nLocal and remote branches have diverged.\n\n%s\n\nYou need to:\n1. Review remote changes\n2. Either merge or rebase\n3. Then push your changes", boundOutput(output))
		}

		if strings.Contains(output, "refusing to merge unrelated histories") {
			return fmt.Errorf("UNRELATED_HISTORIES:\nRepositories have unrelated commit histories.\n\n%s\n\nUse 'git pull --allow-unrelated-histories' if you're sure you want to merge.", boundOutput(output))
		}

		return fmt.Errorf("git pull failed (exit status %d):\n%s", cmd.ProcessState.ExitCode(), boundOutput(output))
	}

	output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
	logger.Debugf("git pull output:\n%s", boundOutput(output))
	if strings.Contains(output, "Already up to date") || strings.Contains(output, "Already up-to-date") {
		return nil
	}

	return nil
}

// abortMerge runs `git merge --abort`, restoring the working tree after a
// conflicted merge. Best-effort: uses its own background context because the
// caller's context is typically already at/near its deadline.
func (s *Service) abortMerge(path string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.newGitCmd(ctx, path, "merge", "--abort").Run(); err != nil {
		logger.WithError(err).Warn("git: merge --abort failed")
	}
}

// abortRebase runs `git rebase --abort`, restoring the branch after an
// interrupted or conflicted pull --rebase. Best-effort, on its own background
// context for the same reason as abortMerge.
func (s *Service) abortRebase(path string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.newGitCmd(ctx, path, "rebase", "--abort").Run(); err != nil {
		logger.WithError(err).Warn("git: rebase --abort failed")
	}
}

// InProgressOperation returns a short description ("merge", "rebase",
// "cherry-pick", "revert") if the repository is in the middle of one of those
// operations, or "" if the tree is in a normal state. Auto-sync must NOT stage
// or commit while one is in progress: `git add -A` on a conflicted file marks
// it resolved and the subsequent commit would embed conflict markers in notes.
func (s *Service) InProgressOperation(path string) string {
	gitDir := filepath.Join(path, ".git")
	for _, c := range []struct{ name, marker string }{
		{"merge", "MERGE_HEAD"},
		{"rebase", "rebase-merge"},
		{"rebase", "rebase-apply"},
		{"cherry-pick", "CHERRY_PICK_HEAD"},
		{"revert", "REVERT_HEAD"},
	} {
		if _, err := os.Stat(filepath.Join(gitDir, c.marker)); err == nil {
			return c.name
		}
	}
	return ""
}

func boundOutput(output string) string {
	if len(output) <= maxGitOutputChars {
		return output
	}
	return fmt.Sprintf("%s\n...[truncated %d chars]", output[:maxGitOutputChars], len(output)-maxGitOutputChars)
}

// Stash saves uncommitted changes to the stash stack.
func (s *Service) Stash(ctx context.Context, path string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git stash: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// -u includes untracked files, so brand-new notes are protected during a
	// pull too (without it, untracked files are left in the working tree).
	cmd := s.newGitCmd(ctx, path, "stash", "push", "-u", "-m", "auto-stash before pull")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git stash timed out after 30s")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		return fmt.Errorf("git stash failed: %w: %s", err, output)
	}

	logger.Debug("git stash: changes stashed successfully")
	return nil
}

// StashPop restores the most recent stashed changes.
func (s *Service) StashPop(ctx context.Context, path string) error {
	if err := s.validateRepoPath(path); err != nil {
		return fmt.Errorf("git stash pop: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "stash", "pop")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git stash pop timed out after 30s")
		}
		output := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		// "No stash entries found" is not an error condition
		if strings.Contains(output, "No stash entries found") {
			return nil
		}
		return fmt.Errorf("git stash pop failed: %w: %s", err, output)
	}

	logger.Debug("git stash pop: changes restored successfully")
	return nil
}

// PullWithStash performs a pull operation, automatically stashing and restoring
// uncommitted changes if necessary.
func (s *Service) PullWithStash(ctx context.Context, path, remote, branch string) error {
	status, err := s.GetStatus(ctx, path)
	if err != nil {
		return fmt.Errorf("checking status before pull: %w", err)
	}

	needsStash := !status.Clean
	if needsStash {
		logger.Debug("git pull: stashing uncommitted changes before pull")
		if err := s.Stash(ctx, path); err != nil {
			return fmt.Errorf("stashing changes before pull: %w", err)
		}
	}

	pullErr := s.Pull(ctx, path, remote, branch)

	if needsStash {
		logger.Debug("git pull: restoring stashed changes after pull")
		if err := s.StashPop(ctx, path); err != nil {
			if pullErr == nil {
				return fmt.Errorf("pull succeeded but failed to restore stashed changes: %w", err)
			}
			return composePullStashError(pullErr, err)
		}
	}

	return pullErr
}

// composePullStashError reports the case where both the pull and the stash pop
// failed: the user's uncommitted changes stay trapped in the stash, so the
// error must say so — a log warning alone gives the caller no signal.
func composePullStashError(pullErr, popErr error) error {
	return fmt.Errorf("pull failed (%w) and stashed changes could not be restored — they remain in the stash, recover with `git stash pop`: %v", pullErr, popErr)
}

// AheadBehind represents the commit difference between local and remote branches.
type AheadBehind struct {
	Ahead  int
	Behind int
}

// GetAheadBehind returns the number of commits the local branch is ahead/behind
// the remote tracking branch.
func (s *Service) GetAheadBehind(ctx context.Context, path, branch string) (*AheadBehind, error) {
	if err := s.validateRepoPath(path); err != nil {
		return nil, fmt.Errorf("git rev-list: %w", err)
	}
	if err := validateRefArg("branch", branch); err != nil {
		return nil, fmt.Errorf("git rev-list: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Compare against the branch's actual configured upstream rather than a
	// hardcoded origin/<branch>, so non-"origin" remotes report correctly.
	refSpec := fmt.Sprintf("%s...%s@{upstream}", branch, branch)
	cmd := s.newGitCmd(ctx, path, "rev-list", "--left-right", "--count", refSpec)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		stderrStr := stderr.String()
		// No upstream configured / tracking ref not fetched yet → ahead/behind
		// is genuinely undefined (not an error, and not "diverged").
		if strings.Contains(stderrStr, "unknown revision") ||
			strings.Contains(stderrStr, "no upstream") ||
			strings.Contains(stderrStr, "No upstream") {
			return &AheadBehind{Ahead: 0, Behind: 0}, nil
		}
		return nil, fmt.Errorf("git rev-list failed: %w: %s", err, stderrStr)
	}

	output := strings.TrimSpace(stdout.String())
	parts := strings.Split(output, "\t")
	if len(parts) != 2 {
		return nil, fmt.Errorf("unexpected rev-list output: %s", output)
	}

	var ahead, behind int
	if _, err := fmt.Sscanf(parts[0], "%d", &ahead); err != nil {
		return nil, fmt.Errorf("parsing ahead count: %w", err)
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &behind); err != nil {
		return nil, fmt.Errorf("parsing behind count: %w", err)
	}

	return &AheadBehind{Ahead: ahead, Behind: behind}, nil
}

// RetryConfig configures retry behavior for network operations.
type RetryConfig struct {
	MaxRetries     int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
}

// DefaultRetryConfig returns sensible defaults for retry configuration.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:     3,
		InitialBackoff: 1 * time.Second,
		MaxBackoff:     30 * time.Second,
	}
}

// PushWithRetry attempts to push with exponential backoff on failure.
func (s *Service) PushWithRetry(ctx context.Context, path, remote, branch string, cfg RetryConfig) error {
	return s.retryOperation(ctx, cfg, "push", func() error {
		return s.Push(ctx, path, remote, branch)
	})
}

// FetchWithRetry attempts to fetch with exponential backoff on failure.
func (s *Service) FetchWithRetry(ctx context.Context, path, remote string, cfg RetryConfig) error {
	return s.retryOperation(ctx, cfg, "fetch", func() error {
		return s.Fetch(ctx, path, remote)
	})
}

// PullWithRetry attempts to pull with exponential backoff on failure.
func (s *Service) PullWithRetry(ctx context.Context, path, remote, branch string, cfg RetryConfig) error {
	return s.retryOperation(ctx, cfg, "pull", func() error {
		return s.Pull(ctx, path, remote, branch)
	})
}

// retryOperation executes an operation with exponential backoff.
func (s *Service) retryOperation(ctx context.Context, cfg RetryConfig, opName string, op func() error) error {
	var lastErr error
	backoff := cfg.InitialBackoff

	for attempt := 0; attempt <= cfg.MaxRetries; attempt++ {
		if err := op(); err != nil {
			lastErr = err

			if ctx.Err() != nil {
				return ctx.Err()
			}

			if attempt == cfg.MaxRetries {
				break
			}

			logger.WithFields(map[string]any{
				"operation": opName,
				"attempt":   attempt + 1,
				"backoff":   backoff,
				"error":     err,
			}).Warn("git operation failed, retrying")

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
				backoff *= 2
				if backoff > cfg.MaxBackoff {
					backoff = cfg.MaxBackoff
				}
			}
			continue
		}
		return nil
	}

	return fmt.Errorf("%s failed after %d retries: %w", opName, cfg.MaxRetries+1, lastErr)
}

func (s *Service) GetStatus(ctx context.Context, path string) (*Status, error) {
	s.ensureLFConfig(ctx, path)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := s.newGitCmd(ctx, path, "status", "--porcelain")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("git status timed out after 5s")
		}
		return nil, fmt.Errorf("git status failed: %w: %s", err, stderr.String())
	}

	status := &Status{
		Clean:      true,
		Modified:   []string{},
		Untracked:  []string{},
		Staged:     []string{},
		Deleted:    []string{},
		Renamed:    []string{},
		Conflicted: []string{},
	}

	lines := strings.Split(stdout.String(), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}

		status.Clean = false

		if len(line) < 3 {
			continue
		}

		indexStatus := line[0]
		workTreeStatus := line[1]
		filename := strings.TrimSpace(line[3:])

		if indexStatus == 'R' || indexStatus == 'C' {
			if idx := strings.Index(filename, " -> "); idx != -1 {
				filename = filename[idx+4:]
			}
			status.Renamed = append(status.Renamed, filename)
			status.Staged = append(status.Staged, filename)
			continue
		}

		if indexStatus == 'U' || workTreeStatus == 'U' ||
			(indexStatus == 'A' && workTreeStatus == 'A') ||
			(indexStatus == 'D' && workTreeStatus == 'D') {
			status.Conflicted = append(status.Conflicted, filename)
			continue
		}

		if indexStatus == '?' && workTreeStatus == '?' {
			status.Untracked = append(status.Untracked, filename)
			continue
		}

		switch indexStatus {
		case 'M':
			status.Staged = append(status.Staged, filename)
		case 'A':
			status.Staged = append(status.Staged, filename)
		case 'D':
			status.Deleted = append(status.Deleted, filename)
			status.Staged = append(status.Staged, filename)
		}

		switch workTreeStatus {
		case 'M':
			status.Modified = append(status.Modified, filename)
		case 'D':
			if indexStatus != 'D' {
				status.Deleted = append(status.Deleted, filename)
			}
		}
	}

	return status, nil
}

func (s *Service) ensureLFConfig(ctx context.Context, path string) {
	cleanPath := filepath.Clean(path)
	if cleanPath == "" {
		return
	}

	if _, loaded := s.configuredRepos.LoadOrStore(cleanPath, struct{}{}); loaded {
		return
	}

	// Only touch config on an actual git repository. Otherwise `git config`
	// fails with "fatal: not in a git directory" which spams the log on
	// data-dir paths that haven't been initialized yet.
	if isRepo, err := s.IsRepository(cleanPath); err != nil || !isRepo {
		// Undo the LoadOrStore so we retry once the directory becomes a repo.
		s.configuredRepos.Delete(cleanPath)
		return
	}

	configs := [][2]string{
		{"core.autocrlf", "false"},
		{"core.eol", "lf"},
		{"core.safecrlf", "false"},
	}

	for _, cfg := range configs {
		if err := s.setGitConfig(ctx, cleanPath, cfg[0], cfg[1]); err != nil {
			logger.WithError(err).Warnf("failed to set git config %s", cfg[0])
		}
	}

	s.ensureIdentity(ctx, cleanPath)
}

// ensureIdentity sets a repo-local commit identity ONLY if the user has none
// configured anywhere. Without this, auto-commit fails outright on a machine
// with no global git identity — a silent stall for a background syncer. We
// never override an existing (e.g. global) identity, and we scope ours to the
// repo so it can't leak into the user's other projects.
func (s *Service) ensureIdentity(ctx context.Context, path string) {
	if s.hasIdentity(ctx, path) {
		return
	}
	if err := s.setGitConfig(ctx, path, "user.name", "YANTA"); err != nil {
		logger.WithError(err).Warn("failed to set fallback git user.name")
	}
	if err := s.setGitConfig(ctx, path, "user.email", "yanta@localhost"); err != nil {
		logger.WithError(err).Warn("failed to set fallback git user.email")
	}
}

// hasIdentity reports whether a commit identity is resolvable (from any scope).
func (s *Service) hasIdentity(ctx context.Context, path string) bool {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := s.newGitCmd(cctx, path, "config", "user.email").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

func (s *Service) setGitConfig(ctx context.Context, path, key, value string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	const maxAttempts = 3
	var lastErr error
	var lastStderr string
	for attempt := 0; attempt < maxAttempts; attempt++ {
		cmd := s.newGitCmd(ctx, path, "config", key, value)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		err := cmd.Run()
		if err == nil {
			return nil
		}
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git config %s timed out", key)
		}
		lastErr = err
		lastStderr = strings.TrimSpace(stderr.String())
		// Another git process holds the config lock; back off and retry briefly.
		if strings.Contains(lastStderr, "could not lock config file") {
			select {
			case <-ctx.Done():
				return fmt.Errorf("git config %s cancelled while waiting for lock", key)
			case <-time.After(time.Duration(50*(attempt+1)) * time.Millisecond):
			}
			continue
		}
		break
	}
	return fmt.Errorf("git config %s failed: %w: %s", key, lastErr, lastStderr)
}
