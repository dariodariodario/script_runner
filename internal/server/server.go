package server

import (
    "encoding/json"
    "embed"
    "fmt"
    "html/template"
    "strconv"
    "io"
    "net/http"
    "os"
    "os/exec"
    "path/filepath"
    "sort"
    "strings"
    "sync"
    "time"

    "script_runner/internal/config"
)

//go:embed templates/*
var tplFS embed.FS

type Server struct {
    cfg *config.Config

    mu    sync.Mutex
    runs  map[string]*Run

    gitRootAbs  string
    outputAbs   string
}

type RunStatus string

const (
    StatusRunning  RunStatus = "running"
    StatusSuccess  RunStatus = "success"
    StatusFailed   RunStatus = "failed"
)

type Run struct {
    ID        string
    Script    string
    Started   time.Time
    Ended     time.Time
    Status    RunStatus
    Stdout    string
    Stderr    string
    ErrText   string
    StdoutSize string
    StderrSize string
    Duration  string `json:"-"`
}

func New(cfg *config.Config) *Server {
    rootAbs, _ := filepath.Abs(cfg.GitRoot)
    outAbs, _ := filepath.Abs(cfg.OutputDir)
    s := &Server{
        cfg:        cfg,
        runs:       make(map[string]*Run),
        gitRootAbs: rootAbs,
        outputAbs:  outAbs,
    }
    s.loadRunsFromDisk()
    return s
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
    mux.HandleFunc("/", s.handleIndex)
    mux.HandleFunc("/dir/", s.handleDir)
    mux.HandleFunc("/run", s.handleRun)
    mux.HandleFunc("/status", s.handleStatus)
    mux.HandleFunc("/output/", s.handleOutput)
    mux.HandleFunc("/git", s.handleGit)
    mux.Handle("/outputs/", http.StripPrefix("/outputs/", http.FileServer(http.Dir(s.outputAbs))))
}

func (s *Server) parse(name string) *template.Template {
    base, err := tplFS.ReadFile("templates/base.tmpl")
    if err != nil { panic(err) }
    page, err := tplFS.ReadFile(name)
    if err != nil { panic(err) }
    t := template.New("base").Funcs(tplFuncs())
    template.Must(t.Parse(string(base)))
    template.Must(t.Parse(string(page)))
    return t
}

func listDirs(root string) ([]string, error) {
    entries, err := os.ReadDir(root)
    if err != nil { return nil, err }
    var dirs []string
    for _, e := range entries {
        if e.IsDir() { dirs = append(dirs, e.Name()) }
    }
    sort.Strings(dirs)
    return dirs, nil
}

func listScripts(dir string) ([]string, error) {
    entries, err := os.ReadDir(dir)
    if err != nil { return nil, err }
    var scripts []string
    for _, e := range entries {
        if e.IsDir() { continue }
        if strings.HasSuffix(e.Name(), ".sh") { scripts = append(scripts, e.Name()) }
    }
    sort.Strings(scripts)
    return scripts, nil
}

func readReadme(dir string) (string, error) {
    p := filepath.Join(dir, "README.md")
    b, err := os.ReadFile(p)
    if err == nil { return string(b), nil }
    p = filepath.Join(dir, "readme.md")
    b, err = os.ReadFile(p)
    if err == nil { return string(b), nil }
    return "", nil
}

func (s *Server) headerCounts() (int, int, int) {
    s.mu.Lock(); defer s.mu.Unlock()
    run, suc, fail := 0, 0, 0
    for _, r := range s.runs {
        switch r.Status {
        case StatusRunning:
            run++
        case StatusSuccess:
            suc++
        case StatusFailed:
            fail++
        }
    }
    return run, suc, fail
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
    if r.URL.Path != "/" { http.NotFound(w, r); return }
    dirs, err := listDirs(s.gitRootAbs)
    if err != nil { http.Error(w, err.Error(), 500); return }
    run, suc, fail := s.headerCounts()
    data := map[string]any{
        "Title": "Script Runner",
        "Dirs": dirs,
        "Counts": map[string]int{"run": run, "suc": suc, "fail": fail},
        "NeedsPassword": s.cfg.PasswordHash != "",
        "NavDirs": dirs,
    }
    t := s.parse("templates/index.tmpl")
    t.ExecuteTemplate(w, "base", data)
}

func (s *Server) handleDir(w http.ResponseWriter, r *http.Request) {
    rel := strings.TrimPrefix(r.URL.Path, "/dir/")
    if rel == "" { http.NotFound(w, r); return }
    abs := filepath.Join(s.gitRootAbs, filepath.Clean(rel))
    // prevent path traversal
    if !within(abs, s.gitRootAbs) { http.Error(w, "invalid path", 400); return }
    scripts, err := listScripts(abs)
    if err != nil { http.Error(w, err.Error(), 500); return }
    readme, _ := readReadme(abs)
    // Which scripts are running in this directory?
    running := map[string]bool{}
    s.mu.Lock()
    for _, run := range s.runs {
        if run.Status == StatusRunning {
            if strings.HasPrefix(filepath.ToSlash(run.Script), filepath.ToSlash(rel)+"/") {
                name := strings.TrimPrefix(filepath.ToSlash(run.Script), filepath.ToSlash(rel)+"/")
                running[name] = true
            }
        }
    }
    s.mu.Unlock()
    run, suc, fail := s.headerCounts()
    data := map[string]any{
        "Title": rel,
        "Rel": rel,
        "Scripts": scripts,
        "Readme": readme,
        "Counts": map[string]int{"run": run, "suc": suc, "fail": fail},
        "NeedsPassword": s.cfg.PasswordHash != "",
        "Running": running,
        "NavDirs": s.navDirs(),
    }
    t := s.parse("templates/dir.tmpl")
    t.ExecuteTemplate(w, "base", data)
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
    if err := r.ParseForm(); err != nil { http.Error(w, "bad form", 400); return }
    dir := r.Form.Get("dir")
    script := r.Form.Get("script")
    pwd := r.Form.Get("password")
    if !config.VerifyPassword(s.cfg, pwd) {
        http.Error(w, "unauthorized", http.StatusUnauthorized)
        return
    }
    absDir := filepath.Join(s.gitRootAbs, filepath.Clean(dir))
    if !within(absDir, s.gitRootAbs) { http.Error(w, "invalid path", 400); return }
    absScript := filepath.Join(absDir, script)
    if !strings.HasSuffix(script, ".sh") {
        http.Error(w, "invalid script", 400); return
    }
    id := time.Now().Format("20060102-150405.000") + "-" + strings.TrimSuffix(script, ".sh")
    stdoutName := fmt.Sprintf("%s-stdout.log", id)
    stderrName := fmt.Sprintf("%s-stderr.log", id)
    stdout := filepath.Join(s.outputAbs, stdoutName)
    stderr := filepath.Join(s.outputAbs, stderrName)

    run := &Run{ID: id, Script: filepath.Join(dir, script), Started: time.Now(), Status: StatusRunning, Stdout: stdoutName, Stderr: stderrName}
    s.mu.Lock(); s.runs[id] = run; s.mu.Unlock()
    _ = s.saveRun(run)

    go func() {
        outF, _ := os.Create(stdout)
        errF, _ := os.Create(stderr)
        defer outF.Close(); defer errF.Close()
        cmd := exec.Command("/bin/bash", absScript)
        cmd.Dir = absDir
        cmd.Stdout = outF
        cmd.Stderr = errF
        err := cmd.Start()
        if err == nil {
            err = cmd.Wait()
        }
        s.mu.Lock()
        defer s.mu.Unlock()
        run.Ended = time.Now()
        if err != nil {
            run.Status = StatusFailed
            run.ErrText = err.Error()
        } else {
            run.Status = StatusSuccess
        }
        _ = s.saveRun(run)
    }()

    http.Redirect(w, r, "/status", http.StatusSeeOther)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
    s.mu.Lock()
    list := make([]*Run, 0, len(s.runs))
    for _, v := range s.runs { list = append(list, v) }
    s.mu.Unlock()
    // Enrich with sizes
    for _, v := range list {
        if v.Stdout != "" {
            if fi, err := os.Stat(filepath.Join(s.outputAbs, v.Stdout)); err == nil { v.StdoutSize = humanBytes(fi.Size()) }
        }
        if v.Stderr != "" {
            if fi, err := os.Stat(filepath.Join(s.outputAbs, v.Stderr)); err == nil { v.StderrSize = humanBytes(fi.Size()) }
        }
        // compute duration
        var d time.Duration
        if v.Status == StatusRunning {
            d = time.Since(v.Started)
        } else if !v.Ended.IsZero() {
            d = v.Ended.Sub(v.Started)
        } else if !v.Started.IsZero() {
            d = time.Since(v.Started)
        }
        v.Duration = prettyDuration(d)
    }
    sort.Slice(list, func(i, j int) bool { return list[i].Started.After(list[j].Started) })
    // Pagination
    page := 1
    per := 20
    if v := r.URL.Query().Get("page"); v != "" { if n, err := strconv.Atoi(v); err == nil && n > 0 { page = n } }
    if v := r.URL.Query().Get("per"); v != "" { if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 { per = n } }
    total := len(list)
    start := (page-1)*per
    if start > total { start = total }
    end := start + per
    if end > total { end = total }
    pageItems := list[start:end]

    run, suc, fail := s.headerCounts()
    data := map[string]any{
        "Title": "Status",
        "Runs": pageItems,
        "Counts": map[string]int{"run": run, "suc": suc, "fail": fail},
        "NeedsPassword": s.cfg.PasswordHash != "",
        "NavDirs": s.navDirs(),
        "Page": page,
        "Per": per,
        "Total": total,
        "HasPrev": page > 1,
        "HasNext": end < total,
    }
    t := s.parse("templates/status.tmpl")
    t.ExecuteTemplate(w, "base", data)
}

func (s *Server) handleOutput(w http.ResponseWriter, r *http.Request) {
    name := strings.TrimPrefix(r.URL.Path, "/output/")
    if name == "" || strings.Contains(name, "/") || strings.Contains(name, "\\") { http.NotFound(w, r); return }
    abs := filepath.Join(s.outputAbs, name)
    if !within(abs, s.outputAbs) { http.Error(w, "invalid path", 400); return }
    b, err := os.ReadFile(abs)
    if err != nil { http.Error(w, err.Error(), 404); return }
    run, suc, fail := s.headerCounts()
    data := map[string]any{
        "Title": "Output",
        "Name": name,
        "Body": string(b),
        "Counts": map[string]int{"run": run, "suc": suc, "fail": fail},
        "NavDirs": s.navDirs(),
    }
    t := s.parse("templates/output.tmpl")
    t.ExecuteTemplate(w, "base", data)
}

func (s *Server) handleGit(w http.ResponseWriter, r *http.Request) {
    run, suc, fail := s.headerCounts()
    data := map[string]any{
        "Title": "Git Update",
        "Counts": map[string]int{"run": run, "suc": suc, "fail": fail},
        "NeedsPassword": s.cfg.PasswordHash != "",
        "GitRoot": s.gitRootAbs,
        "Result": "",
        "Err": "",
        "NavDirs": s.navDirs(),
    }
    if r.Method == http.MethodPost {
        if err := r.ParseForm(); err != nil { http.Error(w, "bad form", 400); return }
        pwd := r.Form.Get("password")
        if !config.VerifyPassword(s.cfg, pwd) {
            http.Error(w, "unauthorized", http.StatusUnauthorized)
            return
        }
        out, err := gitUpdate(s.gitRootAbs)
        data["Result"] = out
        if err != nil { data["Err"] = err.Error() }
    }
    t := s.parse("templates/git.tmpl")
    t.ExecuteTemplate(w, "base", data)
}

func gitUpdate(root string) (string, error) {
    // Ensure directory exists
    if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
        if err == nil { err = fmt.Errorf("not a directory: %s", root) }
        return "", err
    }
    var b strings.Builder
    run := func(name string, args ...string) error {
        cmd := exec.Command(name, args...)
        cmd.Dir = root
        out, err := cmd.CombinedOutput()
        fmt.Fprintf(&b, "$ %s %s\n%s\n", name, strings.Join(args, " "), string(out))
        return err
    }
    // Check git repo
    if err := run("git", "rev-parse", "--is-inside-work-tree"); err != nil {
        return b.String(), fmt.Errorf("not a git repo: %w", err)
    }
    _ = run("git", "fetch", "--all", "--tags", "--prune")
    // Try to fast-forward to upstream if configured
    // Determine upstream ref
    upstreamCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
    upstreamCmd.Dir = root
    upstream, err := upstreamCmd.CombinedOutput()
    fmt.Fprintf(&b, "$ git rev-parse --abbrev-ref --symbolic-full-name @{u}\n%s\n", string(upstream))
    if err == nil {
        u := strings.TrimSpace(string(upstream))
        _ = run("git", "merge", "--ff-only", u)
    } else {
        // Fallback to pull --ff-only (may be a no-op if no upstream)
        _ = run("git", "pull", "--ff-only")
    }
    return b.String(), nil
}

func readAll(r io.Reader) string {
    b, _ := io.ReadAll(r)
    return string(b)
}

func within(path, root string) bool {
    ap, _ := filepath.Abs(path)
    ar, _ := filepath.Abs(root)
    rel, err := filepath.Rel(ar, ap)
    if err != nil { return false }
    return !strings.HasPrefix(rel, "..") && !strings.HasPrefix(filepath.ToSlash(rel), "../")
}

func humanBytes(n int64) string {
    const unit = 1024
    if n < unit {
        return fmt.Sprintf("%d B", n)
    }
    div, exp := int64(unit), 0
    for m := n / unit; m >= unit; m /= unit {
        div *= unit
        exp++
    }
    pre := []string{"KB", "MB", "GB", "TB"}
    return fmt.Sprintf("%.1f %s", float64(n)/float64(div), pre[exp])
}

func prettyDuration(d time.Duration) string {
    if d <= 0 {
        return "0 ms"
    }
    // Under 1 second: show ms
    if d < time.Second {
        return fmt.Sprintf("%d ms", d.Milliseconds())
    }
    // Under 1 minute: seconds with 3 decimals
    if d < time.Minute {
        secs := float64(d) / float64(time.Second)
        return fmt.Sprintf("%.3f sec", secs)
    }
    // Minutes (and possibly hours): show h, m, and seconds with 2 decimals
    hours := int(d / time.Hour)
    d -= time.Duration(hours) * time.Hour
    mins := int(d / time.Minute)
    d -= time.Duration(mins) * time.Minute
    secs := float64(d) / float64(time.Second)
    switch {
    case hours > 0:
        return fmt.Sprintf("%dh %dm %.2f sec", hours, mins, secs)
    default:
        return fmt.Sprintf("%dm %.2f sec", mins, secs)
    }
}

func tplFuncs() template.FuncMap {
    return template.FuncMap{
        "add": func(a, b int) int { return a + b },
        "mul": func(a, b int) int { return a * b },
        "min": func(a, b int) int { if a < b { return a }; return b },
        "divCeil": func(a, b int) int { if b <= 0 { return 0 }; return (a + b - 1) / b },
    }
}

func (s *Server) navDirs() []string {
    dirs, err := listDirs(s.gitRootAbs)
    if err != nil { return nil }
    return dirs
}

func (s *Server) runMetaPath(id string) string {
    return filepath.Join(s.outputAbs, id+".json")
}

func (s *Server) saveRun(run *Run) error {
    path := s.runMetaPath(run.ID)
    b, err := json.MarshalIndent(run, "", "  ")
    if err != nil { return err }
    return os.WriteFile(path, b, 0o644)
}

func (s *Server) loadRunsFromDisk() {
    entries, err := os.ReadDir(s.outputAbs)
    if err != nil { return }
    for _, e := range entries {
        name := e.Name()
        if !strings.HasSuffix(name, ".json") { continue }
        b, err := os.ReadFile(filepath.Join(s.outputAbs, name))
        if err != nil { continue }
        var r Run
        if err := json.Unmarshal(b, &r); err != nil { continue }
        // Ensure Stdout/Stderr default names if missing
        if r.Stdout == "" { r.Stdout = r.ID+"-stdout.log" }
        if r.Stderr == "" { r.Stderr = r.ID+"-stderr.log" }
        s.runs[r.ID] = &r
    }
}
