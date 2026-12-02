package main

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

type options struct {
	owner, repo, branch, output string
	preserveGit                 bool
}

func parseArgs(args []string) (options, error) {
	var o options
	var repo string
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--preserve-git" {
			if seen[a] {
				return o, fmt.Errorf("duplicate option: %s", a)
			}
			seen[a] = true
			o.preserveGit = true
		} else if a == "--branch" || a == "--output" {
			if seen[a] || i+1 == len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
				return o, fmt.Errorf("invalid value for %s", a)
			}
			seen[a] = true
			i++
			if a == "--branch" {
				o.branch = args[i]
			} else {
				o.output = args[i]
			}
		} else if strings.HasPrefix(a, "-") || repo != "" {
			return o, fmt.Errorf("invalid argument: %s", a)
		} else {
			repo = a
		}
	}
	p := strings.Split(repo, "/")
	if len(p) != 2 || p[0] == "" || p[1] == "" || p[0] == "." || p[0] == ".." || p[1] == "." || p[1] == ".." || strings.ContainsAny(repo, "\\?#% ") {
		return o, errors.New("specify the repository as owner/repo")
	}
	o.owner, o.repo = p[0], p[1]
	if o.output == "" {
		o.output = o.repo
	}
	return o, nil
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
		fmt.Println("Usage: repodrop owner/repo [--branch name] [--output path] [--preserve-git]")
		return
	}
	o, err := parseArgs(os.Args[1:])
	if err == nil {
		err = run(o)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(o options) error {
	dest, err := filepath.Abs(o.output)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(dest, cwd)
	if err != nil && filepath.VolumeName(dest) == filepath.VolumeName(cwd) {
		return err
	}
	if err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
		return errors.New("the current directory or its parent cannot be used as the destination")
	}
	parent := filepath.Dir(dest)
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return fmt.Errorf("cannot access the destination's parent directory: %w", err)
	}
	resolvedCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	resolvedDest := filepath.Join(resolvedParent, filepath.Base(dest))
	resolvedRel, err := filepath.Rel(resolvedDest, resolvedCwd)
	if err != nil && filepath.VolumeName(resolvedDest) == filepath.VolumeName(resolvedCwd) {
		return err
	}
	if err == nil && (resolvedRel == "." || (resolvedRel != ".." && !strings.HasPrefix(resolvedRel, ".."+string(filepath.Separator)))) {
		return errors.New("the current directory or its parent cannot be used as the destination")
	}
	info, err := os.Lstat(dest)
	exists := err == nil
	preserveGit := false
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot inspect the destination: %w", err)
	}
	if exists {
		if !info.IsDir() {
			return errors.New("the destination is not a directory")
		}
		if o.preserveGit {
			gitInfo, gitErr := os.Lstat(filepath.Join(dest, ".git"))
			switch {
			case os.IsNotExist(gitErr):
			case gitErr != nil:
				return fmt.Errorf("cannot inspect .git: %w", gitErr)
			case !gitInfo.IsDir():
				return errors.New("--preserve-git requires .git to be a directory; Git worktrees and symbolic links are not supported")
			default:
				preserveGit = true
			}
		}
		st, err := os.Stdin.Stat()
		if err != nil || st.Mode()&os.ModeCharDevice == 0 {
			return errors.New("the destination exists, but confirmation is not available")
		}
		if preserveGit {
			fmt.Fprintf(os.Stderr, "Keep .git and replace all other files in %s? Local files, including uncommitted and ignored files, will be replaced or deleted. [y/N]: ", dest)
		} else {
			fmt.Fprintf(os.Stderr, "Replace folder %s and all its contents? [y/N]: ", dest)
		}
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return errors.New("cannot read the overwrite confirmation")
		}
		if v := strings.ToLower(strings.TrimSpace(line)); v != "y" && v != "yes" {
			return errors.New("operation cancelled")
		}
	}
	tmp, err := os.MkdirTemp(parent, ".repodrop-")
	if err != nil {
		return fmt.Errorf("cannot create a temporary directory: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			if e := os.RemoveAll(tmp); e != nil {
				fmt.Fprintf(os.Stderr, "Cannot remove temporary directory: %s: %v\n", tmp, e)
			}
		}
	}()
	archive := filepath.Join(tmp, "archive.zip")
	f, err := os.Create(archive)
	if err != nil {
		return err
	}
	endpoint := "repos/" + url.PathEscape(o.owner) + "/" + url.PathEscape(o.repo) + "/zipball"
	if o.branch != "" {
		endpoint += "/" + url.PathEscape(o.branch)
	}
	cmd := exec.Command("gh", "api", endpoint)
	cmd.Stdout = f
	// ghのエラーには機密情報が含まれる可能性があるため、そのまま表示しない。
	err = cmd.Run()
	closeErr := f.Close()
	if err != nil {
		return fmt.Errorf("cannot download from GitHub; check gh installation and authentication, repository access, repository and branch names, and network connection: %w", err)
	}
	if closeErr != nil {
		return closeErr
	}
	staging := filepath.Join(tmp, "content")
	if err = os.Mkdir(staging, 0700); err != nil {
		return err
	}
	if err = extract(archive, staging, os.Stderr); err != nil {
		return fmt.Errorf("cannot extract archive: %w", err)
	}
	if preserveGit {
		entries, err := os.ReadDir(staging)
		if err != nil {
			return fmt.Errorf("cannot inspect extracted files: %w", err)
		}
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), ".git") {
				return errors.New("cannot preserve .git: the archive contains a conflicting .git path")
			}
		}
	}
	current, statErr := os.Lstat(dest)
	if exists {
		if statErr != nil || !os.SameFile(info, current) || !current.ModTime().Equal(info.ModTime()) {
			return errors.New("the destination changed after confirmation; operation cancelled")
		}
	} else if !os.IsNotExist(statErr) {
		return errors.New("the destination was created or changed during execution")
	}
	backup := filepath.Join(tmp, "backup")
	if preserveGit {
		keep, err = replacePreservingGit(staging, dest, backup, os.Rename)
	} else {
		keep, err = replaceDestination(staging, dest, backup, exists, os.Rename)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Saved to: %s\n", dest)
	return nil
}

func replacePreservingGit(staging, dest, backup string, rename func(string, string) error) (bool, error) {
	if err := rename(dest, backup); err != nil {
		return false, fmt.Errorf("cannot back up the existing destination: %w", err)
	}
	backupGit := filepath.Join(backup, ".git")
	stagingGit := filepath.Join(staging, ".git")
	if err := rename(backupGit, stagingGit); err != nil {
		if restoreErr := rename(backup, dest); restoreErr != nil {
			return true, fmt.Errorf("cannot preserve .git or restore the destination; backup remains at %s (preserve: %v; recovery: %v)", backup, err, restoreErr)
		}
		return false, fmt.Errorf("cannot preserve .git: %w", err)
	}
	if err := rename(staging, dest); err != nil {
		if gitErr := rename(stagingGit, backupGit); gitErr != nil {
			return true, fmt.Errorf("save and recovery failed; files remain at %s and .git remains at %s (save: %v; recovery: %v)", backup, stagingGit, err, gitErr)
		}
		if restoreErr := rename(backup, dest); restoreErr != nil {
			return true, fmt.Errorf("save and recovery failed; backup remains at %s (save: %v; recovery: %v)", backup, err, restoreErr)
		}
		return false, fmt.Errorf("cannot save the repository: %w", err)
	}
	return false, nil
}

func replaceDestination(staging, dest, backup string, exists bool, rename func(string, string) error) (bool, error) {
	if exists {
		if err := rename(dest, backup); err != nil {
			return false, fmt.Errorf("cannot back up the existing destination: %w", err)
		}
	}
	if err := rename(staging, dest); err != nil {
		if exists {
			if restoreErr := rename(backup, dest); restoreErr != nil {
				return true, fmt.Errorf("save and recovery failed; backup remains at %s (save: %v; recovery: %v)", backup, err, restoreErr)
			}
		}
		return false, fmt.Errorf("cannot save the repository: %w", err)
	}
	return false, nil
}

func extract(filename, dest string, warnings io.Writer) error {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return err
	}
	defer z.Close()
	caseSensitive, err := isCaseSensitive(dest)
	if err != nil {
		return fmt.Errorf("cannot check destination filesystem: %w", err)
	}
	root := ""
	seen := map[string]bool{}
	for _, entry := range z.File {
		name := entry.Name
		if strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
			return fmt.Errorf("invalid archive path: %s", name)
		}
		parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
		for _, p := range parts {
			if p == "" || p == "." || p == ".." || strings.Contains(p, ":") {
				return fmt.Errorf("invalid archive path: %s", name)
			}
		}
		if root == "" {
			root = parts[0]
		}
		if parts[0] != root {
			return errors.New("archive contains multiple root directories")
		}
		if len(parts) == 1 {
			if !entry.FileInfo().IsDir() {
				return errors.New("invalid archive root")
			}
			continue
		}
		rel := path.Join(parts[1:]...)
		key := rel
		if !caseSensitive {
			key = strings.ToLower(rel)
		}
		if seen[key] {
			return fmt.Errorf("duplicate archive path: %s", rel)
		}
		seen[key] = true
		if entry.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintf(warnings, "Skipped symbolic link: %s\n", rel)
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("unsupported file type: %s", rel)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		in, err := entry.Open()
		if err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if entry.Mode()&0111 != 0 {
			mode = 0755
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if root == "" {
		return errors.New("archive is empty")
	}
	return nil
}

func isCaseSensitive(dest string) (sensitive bool, resultErr error) {
	dir, err := os.MkdirTemp(dest, ".repodrop-case-")
	if err != nil {
		return false, err
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil && resultErr == nil {
			resultErr = err
		}
	}()
	upper := filepath.Join(dir, "CaseProbe")
	if err := os.WriteFile(upper, nil, 0600); err != nil {
		return false, err
	}
	_, err = os.Stat(filepath.Join(dir, "caseprobe"))
	if os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, nil
}
