package gui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEscapeURL(t *testing.T) {
	for address, want := range map[string]string{
		"https://example.com/a?b=c#d":     "https://example.com/a?b=c#d",
		"https://example.com/%20?q=가 |\"": "https://example.com/%20?q=%EA%B0%80%20%7C%22",
		"mailto:a@example.com":            "mailto:a@example.com",
		"http://[::1]:80/":                "http://[::1]:80/",
	} {
		if got, err := escapeURL(address); err != nil || got != want {
			t.Errorf("escapeURL(%q) = %q, %v, want %q", address, got, err, want)
		}
	}
	for _, address := range []string{"", "example.com", "--help", "/bin/sh", `C:\run.exe`, "C:/run.exe", "https://a\nb", "://a"} {
		if got, err := escapeURL(address); err == nil {
			t.Errorf("escapeURL(%q) = %q, want an error", address, got)
		}
	}
}

func TestStartDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"": "", dir: dir, file: "", filepath.Join(dir, "missing"): ""} {
		if got := startDirectory(path); got != want {
			t.Errorf("startDirectory(%q) = %q, want %q", path, got, want)
		}
	}
	t.Chdir(dir)
	if got := startDirectory("."); !filepath.IsAbs(got) {
		t.Errorf("startDirectory(.) = %q, want an absolute path", got)
	}
}

func TestExistingPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	dir, err := os.Getwd() // the temporary folder can be behind a link
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "보고서 1.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{file: file, "보고서 1.txt": file, ".": dir} {
		if got, err := existingPath(path); err != nil || got != want {
			t.Errorf("existingPath(%q) = %q, %v, want %q", path, got, err, want)
		}
	}
	for _, path := range []string{"", "missing", filepath.Join(dir, "missing")} {
		if got, err := existingPath(path); err == nil {
			t.Errorf("existingPath(%q) = %q, want an error", path, got)
		}
	}
}

func TestFileName(t *testing.T) {
	for name, want := range map[string]string{"": "", "a.txt": "a.txt", "../b/보고서.txt": "보고서.txt", "a\xff": "a_"} {
		if got := fileName(name); got != want {
			t.Errorf("fileName(%q) = %q, want %q", name, got, want)
		}
	}
}
