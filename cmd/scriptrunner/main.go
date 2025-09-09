package main

import (
    "flag"
    "fmt"
    "log"
    "net/http"
    "os"
    "path/filepath"

    "script_runner/internal/config"
    "script_runner/internal/server"
)

func main() {
    confPath := flag.String("config", "config.conf", "Path to config .conf file")
    setPass := flag.String("p", "", "If set, update config with hashed password and exit")
    addr := flag.String("addr", "", "Override bind address from config (e.g., :8080)")
    flag.Parse()

    cfg, err := config.Load(*confPath)
    if err != nil {
        log.Fatalf("load config: %v", err)
    }

    if *setPass != "" {
        if err := config.SetPassword(*confPath, cfg, *setPass); err != nil {
            log.Fatalf("set password: %v", err)
        }
        fmt.Println("Password hash updated in config.")
        return
    }

    if *addr != "" {
        cfg.BindAddr = *addr
    }

    if cfg.GitRoot == "" {
        log.Fatal("config.git_root is required")
    }
    if cfg.OutputDir == "" {
        log.Fatal("config.output_dir is required")
    }
    if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
        log.Fatalf("ensure output dir: %v", err)
    }
    absGit, _ := filepath.Abs(cfg.GitRoot)
    absOut, _ := filepath.Abs(cfg.OutputDir)
    log.Printf("Git root: %s | Outputs: %s", absGit, absOut)

    srv := server.New(cfg)
    mux := http.NewServeMux()
    srv.RegisterRoutes(mux)

    log.Printf("Listening on %s", cfg.BindAddr)
    if err := http.ListenAndServe(cfg.BindAddr, mux); err != nil {
        log.Fatal(err)
    }
}

