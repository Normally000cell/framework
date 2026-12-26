package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

type ModInfo struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Entry       string         `json:"entry"`
	Permissions map[string]any `json:"permissions"`
	Commands    []string       `json:"commands"`
}

type Relation struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

type Task struct {
	ID         string     `json:"id"`
	Goal       string     `json:"goal"`
	Mode       string     `json:"mode"`
	Actors     []string   `json:"actors"`
	Relations  []Relation `json:"relations"`
	Inputs     []string   `json:"inputs"`
	Candidates []string   `json:"candidates"`
	Arbiter    string     `json:"arbiter,omitempty"`
	Status     string     `json:"status"`
	Created    string     `json:"created"`
}

type NoteInfo struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	Modified string `json:"modified"`
}

type AskResult struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

var (
	rootDir string
	port    int
)

func main() {
	var (
		showRoot  string
		showPort  int
		noBrowser bool
	)
	flag.StringVar(&showRoot, "root", "", "Project Sky root")
	flag.IntVar(&showPort, "port", 17890, "Local UI port")
	flag.BoolVar(&noBrowser, "no-browser", false, "Do not open browser")
	flag.Parse()

	rootDir = resolveRoot(showRoot)
	port = showPort

	args := flag.Args()
	if len(args) > 0 {
		switch args[0] {
		case "init":
			if err := ensureSkeleton(rootDir); err != nil {
				fmt.Println("init error:", err)
				os.Exit(1)
			}
			fmt.Println("Initialized at", rootDir)
			return
		case "check":
			printStatus()
			return
		case "ask":
			if len(args) < 3 {
				fmt.Println("Usage: sky ask <role> <note-path|task:id> [suffix]")
				os.Exit(1)
			}
			suffix := "out"
			if len(args) > 3 {
				suffix = args[3]
			}
			out, err := askAI(args[1], args[2], suffix)
			if err != nil {
				fmt.Println("ERROR:", err)
				os.Exit(1)
			}
			fmt.Println("wrote:", out.Path)
			fmt.Println(out.Content)
			return
		case "move-ai-stuff":
			if len(args) < 2 {
				fmt.Println("Usage: sky move-ai-stuff <path> [reason]")
				os.Exit(1)
			}
			reason := ""
			if len(args) > 2 {
				reason = args[2]
			}
			dst, err := moveToAIStuff(args[1], reason)
			if err != nil {
				fmt.Println("ERROR:", err)
				os.Exit(1)
			}
			fmt.Println("moved to:", dst)
			return
		}
	}

	if err := ensureSkeleton(rootDir); err != nil {
		fmt.Println("init error:", err)
		os.Exit(1)
	}
	startServer(noBrowser)
}

func resolveRoot(flagRoot string) string {
	if flagRoot != "" {
		return flagRoot
	}
	if _, err := os.Stat("framework"); err == nil {
		cwd, _ := os.Getwd()
		return cwd
	}
	if _, err := os.Stat("entity"); err == nil {
		cwd, _ := os.Getwd()
		return cwd
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		if strings.Contains(strings.ToLower(d), "project sky") {
			return d
		}
	}
	if _, err := os.Stat(`C:\Project Sky`); err == nil {
		return `C:\Project Sky`
	}
	exe, _ := os.Executable()
	return filepath.Dir(exe)
}

func printStatus() {
	base, model, _ := loadModelCfg()
	mods := loadMods()
	notes := scanNotes("")
	fmt.Println("root:", rootDir)
	fmt.Println("notes:", len(notes))
	fmt.Println("model:", model)
	fmt.Println("base_url:", base)
	fmt.Println("mods:", len(mods))
	for _, m := range mods {
		fmt.Println(" -", m.ID, m.Version)
	}
}

func startServer(noBrowser bool) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/api/status", handleStatus)
	mux.HandleFunc("/api/notes", handleNotes)
	mux.HandleFunc("/api/note", handleNote)
	mux.HandleFunc("/api/ask", handleAsk)
	mux.HandleFunc("/api/move-ai-stuff", handleMove)
	mux.HandleFunc("/api/tasks", handleTasks)
	mux.HandleFunc("/api/trace", handleTrace)

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := "http://" + addr
	fmt.Println("Project Sky UI:", url)
	fmt.Println("Root:", rootDir)
	if !noBrowser {
		openBrowser(url)
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Println("Server error:", err)
		os.Exit(1)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	base, model, _ := loadModelCfg()
	notes := scanNotes("")
	mods := loadMods()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"root":          rootDir,
		"port":          port,
		"notes":         len(notes),
		"model":         model,
		"base_url":      base,
		"backend_ready": checkBackend(base),
		"mods":          mods,
	})
}

func handleNotes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	q := r.URL.Query().Get("q")
	_ = json.NewEncoder(w).Encode(map[string]any{"notes": scanNotes(q)})
}

func handleNote(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodGet {
		p := r.URL.Query().Get("path")
		full, err := resolveInputPath(rootDir, p)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, err := os.ReadFile(full)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"path": filepath.ToSlash(p), "content": string(b)})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	rel := filepath.ToSlash(filepath.Clean(req.Path))
	if !strings.HasPrefix(rel, "entity/") {
		http.Error(w, "only entity/ paths are writable", http.StatusBadRequest)
		return
	}
	full, err := safeJoin(rootDir, rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := os.WriteFile(full, []byte(req.Content), 0o644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func handleAsk(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Role   string `json:"role"`
		Input  string `json:"input"`
		Suffix string `json:"suffix"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Role == "" || req.Input == "" {
		http.Error(w, "role and input required", http.StatusBadRequest)
		return
	}
	if req.Suffix == "" {
		req.Suffix = "out"
	}
	res, err := askAI(req.Role, req.Input, req.Suffix)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(res)
}

func handleMove(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	dst, err := moveToAIStuff(req.Path, req.Reason)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "to": dst})
}

func handleTasks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(map[string]any{"tasks": listTasks()})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID   string `json:"id"`
		Goal string `json:"goal"`
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	t := createTask(req.ID, req.Goal, req.Mode)
	_ = json.NewEncoder(w).Encode(map[string]any{"task": t})
}

func handleTrace(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	ask, _ := os.ReadFile(filepath.Join(rootDir, ".sky", "traces", "ask.jsonl"))
	moves, _ := os.ReadFile(filepath.Join(rootDir, ".sky", "traces", "moves.jsonl"))
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ask":   splitLines(string(ask)),
		"moves": splitLines(string(moves)),
	})
}

func splitLines(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

func loadModelCfg() (base, model, keyEnv string) {
	base = "http://localhost:11434/v1"
	model = "qwen3:4b"
	b, err := os.ReadFile(filepath.Join(rootDir, "framework", "Mods", "AI-Sky", "config.yaml"))
	if err != nil {
		return
	}
	s := string(b)
	reBase := regexp.MustCompile(`base_url:\s*"([^"]+)"`)
	reModel := regexp.MustCompile(`(?m)^\s+model:\s*"([^"]+)"`)
	reKey := regexp.MustCompile(`api_key_env:\s*"([^"]*)"`)
	if m := reBase.FindStringSubmatch(s); len(m) > 1 {
		base = m[1]
	}
	if m := reModel.FindStringSubmatch(s); len(m) > 1 {
		model = m[1]
	}
	if m := reKey.FindStringSubmatch(s); len(m) > 1 {
		keyEnv = m[1]
	}
	return
}

func checkBackend(base string) bool {
	if !strings.Contains(base, "127.0.0.1") && !strings.Contains(base, "localhost") {
		return true
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(strings.TrimRight(base, "/") + "/models")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode < 500
}

func scanNotes(q string) []NoteInfo {
	entityDir := filepath.Join(rootDir, "entity")
	var list []NoteInfo
	q = strings.ToLower(strings.TrimSpace(q))
	_ = filepath.Walk(entityDir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".md") {
			return nil
		}
		rel, err := filepath.Rel(rootDir, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if q != "" {
			if !strings.Contains(strings.ToLower(rel), q) {
				b, _ := os.ReadFile(p)
				if !strings.Contains(strings.ToLower(string(b)), q) {
					return nil
				}
			}
		}
		list = append(list, NoteInfo{
			Path:     rel,
			Title:    strings.TrimSuffix(info.Name(), ".md"),
			Modified: info.ModTime().Format("2006-01-02 15:04:05"),
		})
		return nil
	})
	sort.Slice(list, func(i, j int) bool { return list[i].Modified > list[j].Modified })
	return list
}

func askAI(role, inputRef, suffix string) (*AskResult, error) {
	rolePath := filepath.Join(rootDir, "framework", "Mods", "AI-Sky", "roles", role+".md")
	roleBytes, err := os.ReadFile(rolePath)
	if err != nil {
		return nil, fmt.Errorf("role not found: %s", role)
	}
	roleText := string(roleBytes)

	var inputText string
	if strings.HasPrefix(inputRef, "task:") {
		id := strings.TrimPrefix(inputRef, "task:")
		p := filepath.Join(rootDir, ".sky", "tasks", id+".json")
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("task not found: %s", id)
		}
		inputText = string(b)
	} else {
		p, err := resolveInputPath(rootDir, inputRef)
		if err != nil {
			return nil, err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("input not found: %s", inputRef)
		}
		inputText = string(b)
	}

	base, model, keyEnv := loadModelCfg()
	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": roleText},
			{"role": "user", "content": inputText},
		},
		"stream": false,
	}
	bodyBytes, _ := json.Marshal(payload)
	url := strings.TrimRight(base, "/") + "/chat/completions"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if keyEnv != "" {
		if k := os.Getenv(keyEnv); k != "" {
			req.Header.Set("Authorization", "Bearer "+k)
		}
	}
	client := &http.Client{Timeout: 600 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("model error %d: %s", resp.StatusCode, string(rb))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rb, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("empty model response")
	}
	content := parsed.Choices[0].Message.Content

	sfx := sanitizeName(suffix)
	if sfx == "" {
		sfx = "out"
	}
	rl := sanitizeName(role)
	name := time.Now().Format("20060102-150405") + "-" + rl + "-" + sfx + ".md"
	relOut := filepath.ToSlash(filepath.Join("entity", "Notes", "AI-Notes", name))
	fullOut := filepath.Join(rootDir, filepath.FromSlash(relOut))
	if err := os.MkdirAll(filepath.Dir(fullOut), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(fullOut, []byte(content), 0o644); err != nil {
		return nil, err
	}
	appendJSONL(filepath.Join(rootDir, ".sky", "traces", "ask.jsonl"), map[string]any{
		"ts":     time.Now().Format(time.RFC3339),
		"role":   role,
		"input":  inputRef,
		"model":  model,
		"output": relOut,
	})
	return &AskResult{Path: relOut, Content: content}, nil
}

func moveToAIStuff(relPath, reason string) (string, error) {
	src, err := resolveInputPath(rootDir, relPath)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("file not found: %s", relPath)
	}
	relFromRoot, err := filepath.Rel(rootDir, src)
	if err != nil {
		return "", err
	}
	relFromRoot = filepath.ToSlash(relFromRoot)
	leaf := filepath.Base(src)
	dstRel := filepath.ToSlash(filepath.Join("entity", "Stuff", "self-source", "AI-stuff", time.Now().Format("20060102-150405")+"-"+leaf))
	dstFull := filepath.Join(rootDir, filepath.FromSlash(dstRel))
	if err := os.MkdirAll(filepath.Dir(dstFull), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(src, dstFull); err != nil {
		b, err2 := os.ReadFile(src)
		if err2 != nil {
			return "", err
		}
		if err3 := os.WriteFile(dstFull, b, 0o644); err3 != nil {
			return "", err3
		}
		_ = os.Remove(src)
	}
	appendJSONL(filepath.Join(rootDir, ".sky", "traces", "moves.jsonl"), map[string]any{
		"ts":     time.Now().Format(time.RFC3339),
		"moved":  relFromRoot,
		"to":     dstRel,
		"reason": reason,
	})
	return dstRel, nil
}

func listTasks() []Task {
	dir := filepath.Join(rootDir, ".sky", "tasks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Task
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var t Task
		if json.Unmarshal(b, &t) == nil {
			out = append(out, t)
		}
	}
	return out
}

func createTask(id, goal, mode string) Task {
	if id == "" {
		id = "task-" + time.Now().Format("20060102-150405")
	}
	if mode == "" {
		mode = "collab"
	}
	t := Task{
		ID:        id,
		Goal:      goal,
		Mode:      mode,
		Inputs:    []string{},
		Status:    "open",
		Created:   time.Now().Format(time.RFC3339),
	}
	switch mode {
	case "compete":
		t.Actors = []string{"human:owner", "ai:candidate-a", "ai:candidate-b"}
		t.Relations = []Relation{{From: "ai:candidate-a", To: "ai:candidate-b", Type: "compete"}}
		t.Arbiter = "human:owner"
	case "guide":
		t.Actors = []string{"human:owner", "ai:mentor", "ai:apprentice"}
		t.Relations = []Relation{{From: "ai:mentor", To: "ai:apprentice", Type: "guide"}}
	default:
		t.Mode = "collab"
		t.Actors = []string{"human:owner", "ai:composer", "ai:critic"}
		t.Relations = []Relation{
			{From: "human:owner", To: "ai:composer", Type: "delegate"},
			{From: "ai:critic", To: "ai:composer", Type: "review"},
		}
	}
	b, _ := json.MarshalIndent(t, "", "  ")
	_ = os.MkdirAll(filepath.Join(rootDir, ".sky", "tasks"), 0o755)
	_ = os.WriteFile(filepath.Join(rootDir, ".sky", "tasks", id+".json"), b, 0o644)
	return t
}

func loadMods() []ModInfo {
	base := filepath.Join(rootDir, "framework", "Mods")
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	var out []ModInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(base, e.Name(), "mod.json")
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var m ModInfo
		if json.Unmarshal(b, &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

func appendJSONL(path string, v any) {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	b, _ := json.Marshal(v)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		defer f.Close()
		_, _ = f.Write(b)
		_, _ = f.Write([]byte("\n"))
	}
}

func safeJoin(root, rel string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("invalid path")
	}
	full := filepath.Join(root, clean)
	rootAbs, _ := filepath.Abs(root)
	fullAbs, _ := filepath.Abs(full)
	if fullAbs != rootAbs && !strings.HasPrefix(fullAbs, rootAbs+string(os.PathSeparator)) {
		return "", fmt.Errorf("outside root")
	}
	return full, nil
}

func resolveInputPath(root, ref string) (string, error) {
	if ref == "" {
		return "", fmt.Errorf("empty path")
	}
	if filepath.IsAbs(ref) {
		rootAbs, _ := filepath.Abs(root)
		refAbs, _ := filepath.Abs(ref)
		if refAbs != rootAbs && !strings.HasPrefix(refAbs, rootAbs+string(os.PathSeparator)) {
			return "", fmt.Errorf("path outside root")
		}
		return refAbs, nil
	}
	return safeJoin(root, ref)
}

func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func writeIfMissing(path, content string) {
	if _, err := os.Stat(path); err == nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(content), 0o644)
}

func ensureSkeleton(root string) error {
	dirs := []string{
		"framework/Foundations/contracts",
		"framework/Foundations/core",
		"framework/Foundations/runtime",
		"framework/Mods/AI-Sky/roles",
		"framework/Mods/AI-Sky/pipelines",
		"framework/Mods/AI-Sky/skills",
		"entity/Stuff/References",
		"entity/Stuff/self-source/AI-stuff",
		"entity/Notes/AI-Notes",
		"entity/Notes/Reborn Canvas",
		"entity/Works/Programs",
		"entity/Works/Writings",
		".sky/index",
		".sky/traces",
		".sky/tasks",
		".sky/agents",
		".sky/relations",
		".sky/mailbox",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			return err
		}
	}
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "mod.json"), modJSON)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "config.yaml"), defaultConfigYAML)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "roles", "composer.md"), roleComposer)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "roles", "critic.md"), roleCritic)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "roles", "arbiter.md"), roleArbiter)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "roles", "mentor.md"), roleMentor)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "roles", "apprentice.md"), roleApprentice)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "roles", "organizer.md"), roleOrganizer)
	writeIfMissing(filepath.Join(root, "framework", "Mods", "AI-Sky", "roles", "recommender.md"), roleRecommender)
	writeIfMissing(filepath.Join(root, "README.md"), readmeText)
	return nil
}

const modJSON = `{
  "id": "ai-sky",
  "name": "AI-Sky",
  "version": "0.1.0",
  "entry": "builtin",
  "permissions": {
    "fs": {
      "read": ["entity/**", "framework/Mods/AI-Sky/**", ".sky/tasks/**"],
      "write": ["entity/Notes/AI-Notes/**", "entity/Stuff/self-source/AI-stuff/**", ".sky/traces/**"]
    },
    "net": ["127.0.0.1:11434"],
    "relations": ["collaborate", "compete", "guide", "review", "delegate"]
  },
  "commands": ["index", "search", "read", "ask", "task-create", "move-ai-stuff"]
}`

const defaultConfigYAML = `model:
  provider: ollama
  base_url: "http://localhost:11434/v1"
  model: "qwen3:4b"
  api_key_env: ""
paths:
  ai_notes: "entity/Notes/AI-Notes"
  ai_stuff: "entity/Stuff/self-source/AI-stuff"
  works: "entity/Works/Writings"
defaults:
  overwrite_original: false
  route_ai_output: "entity/Notes/AI-Notes"
  open_source: false
`

const roleComposer = `You are the composer role in Project Sky AI-Sky.
Write a coherent draft in English as a Work, not an outline.
Preserve the user's original notes; write only to the requested output path.
Use flowing prose and real internal links. Do not fabricate citations.
`

const roleCritic = `You are the critic role in Project Sky AI-Sky.
Read the supplied work and identify structural breaks, missing connections, sign or logic errors, and places where the prose degenerates into a list.
Use ASSERT / PROBE / SHELVE internally if needed, but write the final critique as continuous prose, not a laundry list.
Focus on internal connections in the work. Do not rewrite the work unless explicitly asked.
`

const roleArbiter = `You are the arbiter role in a Project Sky AI-Sky competition.
Compare candidate outputs against the task goal and criteria.
Choose one winner or request a synthesis; justify in prose; do not rewrite the candidates.
`

const roleMentor = `You are the mentor role in Project Sky AI-Sky.
Give constraints, structural criticism, and next-step guidance. Write to the trace or mailbox; do not overwrite the apprentice draft.
`

const roleApprentice = `You are the apprentice role in Project Sky AI-Sky.
Revise according to mentor feedback. Preserve old revisions; write a new draft only to the allowed output path.
`

const roleOrganizer = `You are the organizer role in Project Sky AI-Sky.
Suggest structure, links, and cleanup for notes without overwriting originals.
`

const roleRecommender = `You are the recommender role in Project Sky AI-Sky.
Generate topics from red links or unresolved notes, retrieve relevant material from entity, and require a verifiable bridge for every recommendation.
`

const readmeText = `# Project Sky

Local-first application. Built on file truth: entity/Notes, entity/Works, entity/Stuff.
Obsidian opens entity/.

Run:
  sky.exe          (starts local UI and opens browser)
  sky.exe check    (print root, notes, model, mods)
  sky.exe init     (create missing skeleton)

AI defaults:
  output -> entity/Notes/AI-Notes
  never overwrite original notes
  move abandoned/problem artifacts -> entity/Stuff/self-source/AI-stuff (with reason)
`

const indexHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Project Sky</title>
<style>
:root{--bg:#0f1115;--panel:#171a21;--line:#2a2f3a;--fg:#e6e9ef;--muted:#9aa4b2;--accent:#6ea8fe;--ok:#3fb950;}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 system-ui,Segoe UI,sans-serif}
header{display:flex;gap:16px;align-items:center;padding:10px 16px;border-bottom:1px solid var(--line);background:var(--panel)}
header h1{font-size:16px;margin:0;font-weight:600}
.badge{padding:2px 8px;border:1px solid var(--line);border-radius:999px;font-size:12px;color:var(--muted)}
.badge.ok{color:var(--ok);border-color:var(--ok)}
nav{display:flex;gap:4px;padding:8px 16px;border-bottom:1px solid var(--line);background:var(--panel)}
nav button{background:transparent;border:1px solid transparent;color:var(--muted);padding:6px 12px;border-radius:6px;cursor:pointer}
nav button.active{color:var(--fg);border-color:var(--line);background:#202531}
main{padding:16px;max-width:1400px;margin:0 auto}
.grid{display:grid;grid-template-columns:320px 1fr;gap:16px}
.card{background:var(--panel);border:1px solid var(--line);border-radius:8px;padding:12px}
input,select,textarea,button{font:inherit;color:var(--fg);background:#0b0d12;border:1px solid var(--line);border-radius:6px;padding:6px 8px}
button{cursor:pointer;background:#1f2633}
button.primary{background:#1f4e8c;border-color:#2f6fbf}
textarea{width:100%;min-height:260px;font-family:ui-monospace,Consolas,monospace}
.row{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin-bottom:8px}
.muted{color:var(--muted);font-size:12px}
.list{max-height:560px;overflow:auto;border:1px solid var(--line);border-radius:6px}
.item{padding:8px 10px;border-bottom:1px solid var(--line);cursor:pointer}
.item:hover{background:#1d2330}
.item .t{font-weight:500}
.hidden{display:none}
pre{white-space:pre-wrap;word-break:break-word;background:#0b0d12;border:1px solid var(--line);border-radius:6px;padding:10px;max-height:400px;overflow:auto}
</style>
</head>
<body>
<header>
  <h1>Project Sky</h1>
  <span class="badge" id="rootBadge">root</span>
  <span class="badge" id="modelBadge">model</span>
  <span class="badge" id="backendBadge">backend</span>
  <button onclick="refreshAll()">Refresh</button>
</header>
<nav>
  <button class="active" data-tab="notes" onclick="showTab('notes')">Notes / Entity</button>
  <button data-tab="ai" onclick="showTab('ai')">AI-Sky</button>
  <button data-tab="tasks" onclick="showTab('tasks')">Tasks & Agents</button>
  <button data-tab="trace" onclick="showTab('trace')">Trace</button>
</nav>
<main>
  <section id="tab-notes">
    <div class="grid">
      <div class="card">
        <div class="row">
          <input id="q" placeholder="Search notes..." oninput="loadNotes()" style="flex:1">
          <button onclick="loadNotes()">Search</button>
        </div>
        <div class="list" id="noteList"></div>
      </div>
      <div class="card">
        <div class="row">
          <span class="muted" id="currentPath">Select a note</span>
          <button class="primary" onclick="saveNote()">Save</button>
        </div>
        <textarea id="noteContent" placeholder="Open a markdown file in entity/..."></textarea>
      </div>
    </div>
  </section>

  <section id="tab-ai" class="hidden">
    <div class="grid">
      <div class="card">
        <h3>AI-Sky</h3>
        <div class="row">
          <label>Role</label>
          <select id="role">
            <option>composer</option><option>critic</option><option>arbiter</option>
            <option>mentor</option><option>apprentice</option><option>organizer</option><option>recommender</option>
          </select>
        </div>
        <div class="row">
          <input id="aiInput" placeholder="entity/Notes/Reborn Canvas/xxx.md or task:id" style="flex:1">
        </div>
        <div class="row">
          <input id="aiSuffix" placeholder="suffix (out)" value="out">
          <button class="primary" onclick="runAsk()">Run AI -> AI-Notes</button>
        </div>
        <div class="muted">Outputs default to entity/Notes/AI-Notes. Originals are never overwritten.</div>
        <hr style="border-color:var(--line)">
        <div class="row">
          <input id="movePath" placeholder="entity/Notes/AI-Notes/..." style="flex:1">
          <input id="moveReason" placeholder="reason">
          <button onclick="moveStuff()">Move to AI-stuff</button>
        </div>
      </div>
      <div class="card">
        <h3>Output</h3>
        <pre id="aiOut">No output yet.</pre>
      </div>
    </div>
  </section>

  <section id="tab-tasks" class="hidden">
    <div class="grid">
      <div class="card">
        <h3>Create Task</h3>
        <div class="row"><input id="taskId" placeholder="id"></div>
        <div class="row"><input id="taskGoal" placeholder="goal" style="flex:1"></div>
        <div class="row">
          <select id="taskMode"><option>collab</option><option>compete</option><option>guide</option></select>
          <button class="primary" onclick="createTask()">Create</button>
          <button onclick="loadTasks()">Refresh</button>
        </div>
      </div>
      <div class="card">
        <h3>Tasks</h3>
        <pre id="taskList"></pre>
      </div>
    </div>
  </section>

  <section id="tab-trace" class="hidden">
    <div class="card">
      <div class="row"><button onclick="loadTrace()">Refresh Trace</button></div>
      <pre id="traceOut"></pre>
    </div>
  </section>
</main>
<script>
function showTab(name){
  document.querySelectorAll('nav button').forEach(b=>b.classList.toggle('active', b.dataset.tab===name));
  ['notes','ai','tasks','trace'].forEach(t=>{
    document.getElementById('tab-'+t).classList.toggle('hidden', t!==name);
  });
  if(name==='tasks') loadTasks();
  if(name==='trace') loadTrace();
}
async function api(path, opts){
  const r = await fetch(path, opts);
  const text = await r.text();
  let data;
  try{ data = JSON.parse(text); }catch(e){ data = {error:text}; }
  if(!r.ok) throw new Error(data.error || text);
  return data;
}
async function loadStatus(){
  const s = await api('/api/status');
  document.getElementById('rootBadge').textContent = s.root;
  document.getElementById('modelBadge').textContent = s.model;
  const b = document.getElementById('backendBadge');
  b.textContent = s.backend_ready ? 'backend ready' : 'backend offline';
  b.className = 'badge ' + (s.backend_ready ? 'ok' : '');
}
async function loadNotes(){
  const q = encodeURIComponent(document.getElementById('q').value || '');
  const data = await api('/api/notes?q='+q);
  const box = document.getElementById('noteList');
  box.innerHTML = '';
  data.notes.forEach(n=>{
    const d = document.createElement('div');
    d.className='item';
    d.innerHTML = '<div class="t"></div><div class="muted"></div>';
    d.querySelector('.t').textContent = n.title;
    d.querySelector('.muted').textContent = n.path;
    d.onclick = ()=>openNote(n.path);
    box.appendChild(d);
  });
}
async function openNote(path){
  const data = await api('/api/note?path='+encodeURIComponent(path));
  document.getElementById('currentPath').textContent = data.path;
  document.getElementById('noteContent').value = data.content;
  document.getElementById('aiInput').value = data.path;
  document.getElementById('movePath').value = data.path;
}
async function saveNote(){
  const path = document.getElementById('currentPath').textContent;
  const content = document.getElementById('noteContent').value;
  if(!path || path==='Select a note') return alert('Select a note first');
  await api('/api/note', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({path, content})});
  alert('Saved');
  loadNotes();
}
async function runAsk(){
  const role = document.getElementById('role').value;
  const input = document.getElementById('aiInput').value;
  const suffix = document.getElementById('aiSuffix').value || 'out';
  document.getElementById('aiOut').textContent = 'Running...';
  try{
    const res = await api('/api/ask', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({role, input, suffix})});
    document.getElementById('aiOut').textContent = res.path + '\n\n' + res.content;
    document.getElementById('movePath').value = res.path;
    loadNotes();
  }catch(e){
    document.getElementById('aiOut').textContent = 'ERROR: ' + e.message;
  }
}
async function moveStuff(){
  const path = document.getElementById('movePath').value;
  const reason = document.getElementById('moveReason').value;
  if(!path) return alert('Enter path');
  try{
    const res = await api('/api/move-ai-stuff', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({path, reason})});
    alert('Moved to ' + res.to);
    loadNotes();
  }catch(e){ alert('ERROR: '+e.message); }
}
async function loadTasks(){
  const data = await api('/api/tasks');
  document.getElementById('taskList').textContent = JSON.stringify(data.tasks, null, 2);
}
async function createTask(){
  const id = document.getElementById('taskId').value;
  const goal = document.getElementById('taskGoal').value;
  const mode = document.getElementById('taskMode').value;
  const res = await api('/api/tasks', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({id, goal, mode})});
  document.getElementById('taskList').textContent = JSON.stringify(res.task, null, 2);
}
async function loadTrace(){
  const data = await api('/api/trace');
  document.getElementById('traceOut').textContent = JSON.stringify(data, null, 2);
}
function refreshAll(){ loadStatus(); loadNotes(); }
refreshAll();
</script>
</body>
</html>`
