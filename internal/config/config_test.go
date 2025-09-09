package config

import "testing"

func TestPasswordHashing(t *testing.T) {
    cfg := &Config{}
    // Use a temp path via t.TempDir
    path := t.TempDir() + "/c.conf"
    if err := Save(path, cfg); err != nil {
        t.Fatal(err)
    }
    if err := SetPassword(path, cfg, "secret"); err != nil {
        t.Fatal(err)
    }
    if !VerifyPassword(cfg, "secret") {
        t.Fatal("expected password to verify")
    }
    if VerifyPassword(cfg, "wrong") {
        t.Fatal("expected wrong password to fail")
    }
}

