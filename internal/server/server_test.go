package server

import (
    "os"
    "path/filepath"
    "testing"

    "script_runner/internal/config"
)

func TestListScripts(t *testing.T) {
    dir := t.TempDir()
    os.WriteFile(filepath.Join(dir, "a.sh"), []byte("echo hi"), 0o755)
    os.WriteFile(filepath.Join(dir, "b.txt"), []byte("nope"), 0o644)
    got, err := listScripts(dir)
    if err != nil { t.Fatal(err) }
    if len(got) != 1 || got[0] != "a.sh" { t.Fatalf("want [a.sh], got %v", got) }
}

func TestVerifyPasswordBypassesWhenEmpty(t *testing.T) {
    cfg := &config.Config{}
    if !config.VerifyPassword(cfg, "anything") {
        t.Fatal("expected allow when no password configured")
    }
}

