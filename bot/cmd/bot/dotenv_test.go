package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "# comment\n\nDOTENV_PLAIN=http://localhost:8080\nexport DOTENV_EXPORTED=yes\nDOTENV_QUOTED=\"a b\"\nDOTENV_SINGLE='x=y'\nDOTENV_SHELL=from-file\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"DOTENV_PLAIN", "DOTENV_EXPORTED", "DOTENV_QUOTED", "DOTENV_SINGLE"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("DOTENV_SHELL", "from-shell")

	if err := loadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"DOTENV_PLAIN":    "http://localhost:8080",
		"DOTENV_EXPORTED": "yes",
		"DOTENV_QUOTED":   "a b",
		"DOTENV_SINGLE":   "x=y",
		"DOTENV_SHELL":    "from-shell",
	}
	for k, v := range want {
		if got := os.Getenv(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	if err := loadDotEnv(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Fatalf("missing file: %v", err)
	}
}

func TestLoadDotEnvBadLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("NOT_A_PAIR\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := loadDotEnv(path); err == nil {
		t.Fatal("want error for a line without =")
	}
}
