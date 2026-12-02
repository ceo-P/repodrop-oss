package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type zipEntry struct {
	name, body string
	mode       os.FileMode
}

func makeArchive(t *testing.T, entries []zipEntry) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "archive.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		out, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseArgs(t *testing.T) {
	o, err := parseArgs([]string{"owner/repo", "--branch", "feature/test", "--output", "folder"})
	if err != nil || o.branch != "feature/test" || o.output != "folder" {
		t.Fatalf("unexpected result: %+v %v", o, err)
	}
	for _, args := range [][]string{{"bad"}, {"a/../x"}, {"a/b", "--branch"}, {"a/b", "--output", "x", "--output", "y"}} {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("accepted invalid arguments: %v", args)
		}
	}
	preserved, err := parseArgs([]string{"owner/repo", "--preserve-git"})
	if err != nil || !preserved.preserveGit {
		t.Fatalf("--preserve-git was not accepted: %+v %v", preserved, err)
	}
	if _, err := parseArgs([]string{"owner/repo", "--preserve-git", "--preserve-git"}); err == nil {
		t.Fatal("accepted duplicate --preserve-git")
	}
}

func TestExtractSkipsSymlink(t *testing.T) {
	archive := makeArchive(t, []zipEntry{{"root/normal.txt", "contents", 0644}, {"root/link", "normal.txt", os.ModeSymlink | 0777}})
	dest := t.TempDir()
	var warnings bytes.Buffer
	if err := extract(archive, dest, &warnings); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "normal.txt"))
	if err != nil || string(data) != "contents" {
		t.Fatalf("file: %q, %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "link")); !os.IsNotExist(err) {
		t.Fatalf("link was not skipped: %v", err)
	}
	if !strings.Contains(warnings.String(), "link") {
		t.Fatal("missing warning")
	}
}

func TestExtractRejectsUnsafeArchives(t *testing.T) {
	for _, entries := range [][]zipEntry{
		{{"root/../../outside", "bad", 0644}},
		{{"root/dir\\file", "bad", 0644}},
		{{"root/a", "a", 0644}, {"root/a", "b", 0644}},
		{{"root/file", "a", 0644}, {"other/file", "b", 0644}},
	} {
		if err := extract(makeArchive(t, entries), t.TempDir(), &bytes.Buffer{}); err == nil {
			t.Errorf("accepted unsafe archive: %+v", entries)
		}
	}
}

func TestExtractCaseDistinctFiles(t *testing.T) {
	archive := makeArchive(t, []zipEntry{{"root/Foo.txt", "upper", 0644}, {"root/foo.txt", "lower", 0644}})
	dest := t.TempDir()
	sensitive, err := isCaseSensitive(dest)
	if err != nil {
		t.Fatal(err)
	}
	err = extract(archive, dest, &bytes.Buffer{})
	if !sensitive {
		if err == nil || !strings.Contains(err.Error(), "duplicate archive path") {
			t.Fatalf("expected a collision error on a case-insensitive filesystem, got %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"Foo.txt": "upper", "foo.txt": "lower"} {
		data, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(data) != want {
			t.Fatalf("%s: got %q, %v; want %q", name, data, err, want)
		}
	}
}

func TestExistingDestinationNeedsInteractiveConfirmation(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "existing")
	if err := os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dest, "keep")
	if err := os.WriteFile(file, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = input
	t.Cleanup(func() { os.Stdin = old; input.Close() })
	if err := run(options{owner: "o", repo: "r", output: dest}); err == nil {
		t.Fatal("expected error")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "original" {
		t.Fatalf("existing file changed: %q, %v", data, err)
	}
}

func TestPreserveGitRejectsGitFile(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "existing")
	if err := os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	gitFile := filepath.Join(dest, ".git")
	if err := os.WriteFile(gitFile, []byte("gitdir: /example"), 0600); err != nil {
		t.Fatal(err)
	}
	err := run(options{owner: "o", repo: "r", output: dest, preserveGit: true})
	if err == nil || !strings.Contains(err.Error(), "Git worktrees") {
		t.Fatalf("expected an unsupported Git worktree error, got %v", err)
	}
	data, err := os.ReadFile(gitFile)
	if err != nil || string(data) != "gitdir: /example" {
		t.Fatalf(".git file changed: %q, %v", data, err)
	}
}

func TestReplaceDestinationFailures(t *testing.T) {
	tests := []struct {
		name        string
		failCalls   map[int]bool
		wantKeep    bool
		wantOldPath string
		wantMessage string
	}{
		{"backup fails", map[int]bool{1: true}, false, "destination", "cannot back up"},
		{"save fails and restores", map[int]bool{2: true}, false, "destination", "cannot save"},
		{"save and restore fail", map[int]bool{2: true, 3: true}, true, "backup", "save and recovery failed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "destination")
			staging := filepath.Join(root, "staging")
			backup := filepath.Join(root, "backup")
			for _, dir := range []string{dest, staging} {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dest, "old.txt"), []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(staging, "new.txt"), []byte("new"), 0600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			rename := func(old, new string) error {
				calls++
				if tc.failCalls[calls] {
					return errors.New("simulated failure")
				}
				return os.Rename(old, new)
			}
			keep, err := replaceDestination(staging, dest, backup, true, rename)
			if err == nil || !strings.Contains(err.Error(), tc.wantMessage) {
				t.Fatalf("unexpected error: %v", err)
			}
			if keep != tc.wantKeep {
				t.Fatalf("keep = %v, want %v", keep, tc.wantKeep)
			}
			if tc.wantKeep && !strings.Contains(err.Error(), backup) {
				t.Fatal("recovery error must identify the backup")
			}
			oldFile := filepath.Join(root, tc.wantOldPath, "old.txt")
			data, err := os.ReadFile(oldFile)
			if err != nil || string(data) != "original" {
				t.Fatalf("original data missing at %s: %q, %v", oldFile, data, err)
			}
		})
	}
}

func TestReplaceDestinationSuccess(t *testing.T) {
	root := t.TempDir()
	dest, staging, backup := filepath.Join(root, "destination"), filepath.Join(root, "staging"), filepath.Join(root, "backup")
	for _, dir := range []string{dest, staging} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dest, "old.txt"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "new.txt"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	keep, err := replaceDestination(staging, dest, backup, true, os.Rename)
	if err != nil || keep {
		t.Fatalf("unexpected result: keep=%v err=%v", keep, err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "new.txt")); err != nil || string(data) != "new" {
		t.Fatalf("new content: %q, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(backup, "old.txt")); err != nil || string(data) != "old" {
		t.Fatalf("backup content: %q, %v", data, err)
	}
}

func TestReplacePreservingGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required for this test")
	}
	root := t.TempDir()
	dest := filepath.Join(root, "destination")
	staging := filepath.Join(root, "staging")
	backup := filepath.Join(root, "backup")
	for _, dir := range []string{dest, staging} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dest}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimRight(string(out), "\r\n")
	}
	git("init", "-q")
	git("remote", "add", "origin", "https://example.com/owner/repo.git")
	for name, content := range map[string]string{"modified.txt": "old", "deleted.txt": "delete"} {
		if err := os.WriteFile(filepath.Join(dest, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "initial")
	commit := git("rev-parse", "HEAD")
	for name, content := range map[string]string{"modified.txt": "new", "added.txt": "added"} {
		if err := os.WriteFile(filepath.Join(staging, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	keep, err := replacePreservingGit(staging, dest, backup, os.Rename)
	if err != nil || keep {
		t.Fatalf("unexpected result: keep=%v err=%v", keep, err)
	}
	if got := git("rev-parse", "HEAD"); got != commit {
		t.Fatalf("commit changed: %s", got)
	}
	if got := git("remote", "get-url", "origin"); got != "https://example.com/owner/repo.git" {
		t.Fatalf("remote changed: %s", got)
	}
	status := git("status", "--porcelain")
	for _, expected := range []string{" M modified.txt", " D deleted.txt", "?? added.txt"} {
		if !strings.Contains("\n"+status, "\n"+expected) {
			t.Errorf("missing %q in status:\n%s", expected, status)
		}
	}
}

func TestReplacePreservingGitFailures(t *testing.T) {
	tests := []struct {
		name           string
		failCalls      map[int]bool
		wantKeep       bool
		oldDir, gitDir string
	}{
		{"backup fails", map[int]bool{1: true}, false, "destination", "destination"},
		{"move git fails and restores", map[int]bool{2: true}, false, "destination", "destination"},
		{"move git and restore fail", map[int]bool{2: true, 3: true}, true, "backup", "backup"},
		{"save fails and restores", map[int]bool{3: true}, false, "destination", "destination"},
		{"save and git restore fail", map[int]bool{3: true, 4: true}, true, "backup", "staging"},
		{"save and destination restore fail", map[int]bool{3: true, 5: true}, true, "backup", "backup"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dest, staging, backup := filepath.Join(root, "destination"), filepath.Join(root, "staging"), filepath.Join(root, "backup")
			for _, dir := range []string{dest, staging, filepath.Join(dest, ".git")} {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dest, "old.txt"), []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dest, ".git", "config"), []byte("git data"), 0600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			rename := func(old, new string) error {
				calls++
				if tc.failCalls[calls] {
					return errors.New("simulated failure")
				}
				return os.Rename(old, new)
			}
			keep, err := replacePreservingGit(staging, dest, backup, rename)
			if err == nil || keep != tc.wantKeep {
				t.Fatalf("keep=%v err=%v", keep, err)
			}
			for _, file := range []struct{ path, content string }{
				{filepath.Join(root, tc.oldDir, "old.txt"), "old"},
				{filepath.Join(root, tc.gitDir, ".git", "config"), "git data"},
			} {
				data, readErr := os.ReadFile(file.path)
				if readErr != nil || string(data) != file.content {
					t.Errorf("missing original data %s: %q, %v", file.path, data, readErr)
				}
			}
			if keep && !strings.Contains(err.Error(), filepath.Join(root, tc.gitDir)) {
				t.Errorf("error must identify preserved data: %v", err)
			}
		})
	}
}
