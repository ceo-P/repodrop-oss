package main

import (
	"archive/zip"
	"bytes"
	"os"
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
