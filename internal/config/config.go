package config

import (
    "crypto/rand"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "os"
)

type Config struct {
    // Path to the directory that contains script folders
    GitRoot    string `json:"git_root"`
    // Where to store stdout/stderr logs
    OutputDir  string `json:"output_dir"`
    // HTTP bind address, e.g. ":8080"
    BindAddr   string `json:"bind_addr"`
    // Optional salted password hash for running scripts
    PasswordHash string `json:"password_hash"`
    PasswordSalt string `json:"password_salt"`
}

func Load(path string) (*Config, error) {
    b, err := os.ReadFile(path)
    if err != nil {
        return nil, fmt.Errorf("read config: %w", err)
    }
    var cfg Config
    if err := json.Unmarshal(b, &cfg); err != nil {
        return nil, fmt.Errorf("parse json: %w", err)
    }
    if cfg.BindAddr == "" {
        cfg.BindAddr = ":8080"
    }
    return &cfg, nil
}

func Save(path string, cfg *Config) error {
    b, err := json.MarshalIndent(cfg, "", "  ")
    if err != nil {
        return err
    }
    return os.WriteFile(path, b, 0o600)
}

func SetPassword(path string, cfg *Config, password string) error {
    if password == "" {
        return errors.New("empty password")
    }
    salt := make([]byte, 16)
    if _, err := rand.Read(salt); err != nil {
        return err
    }
    cfg.PasswordSalt = hex.EncodeToString(salt)
    h := sha256.Sum256(append(salt, []byte(password)...))
    cfg.PasswordHash = hex.EncodeToString(h[:])
    return Save(path, cfg)
}

func VerifyPassword(cfg *Config, password string) bool {
    if cfg.PasswordHash == "" || cfg.PasswordSalt == "" {
        return true // No password set
    }
    salt, err := hex.DecodeString(cfg.PasswordSalt)
    if err != nil {
        return false
    }
    h := sha256.Sum256(append(salt, []byte(password)...))
    return hex.EncodeToString(h[:]) == cfg.PasswordHash
}

