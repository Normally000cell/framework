package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	reWiki    = regexp.MustCompile(`\[\[([^\]|#]+)`)
	reCallout = regexp.MustCompile(`(?m)^>\s*\[!([A-Za-z]+)\]`)
	reHan     = regexp.MustCompile(`\p{Han}`)
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: reborn <check|lint|compress|topics|recommend|books> [vault]")
		os.Exit(1)
	}
	cmd := os.Args[1]
	vault := "."
	if len(os.Args) > 2 {
		vault = os.Args[2]
	}
	switch cmd {
	case "check":
		cmdCheck(vault)
	case "lint":
		cmdLint(vault)
	case "compress":
		cmdCompress(vault)
	case "topics":
		cmdTopics(vault)
	case "recommend":
		cmdRecommend(vault)
	case "books":
		cmdBooks(vault)
	default:
		fmt.Println("Unknown command:", cmd)
		os.Exit(1)
	}
}

type Note struct {
	Path, Name, Content string
	Links               []string
}

func load(vault string) []Note {
	var notes []Note
	filepath.Walk(vault, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(p), ".md") {
			b, _ := os.ReadFile(p)
			c := string(b)
			var links []string
			for _, m := range reWiki.FindAllStringSubmatch(c, -1) {
				links = append(links, strings.TrimSpace(m[1]))
			}
			rel, _ := filepath.Rel(vault, p)
			notes = append(notes, Note{p, rel, c, links})
		}
		return nil
	})
	return notes
}

func noteName(n Note) string {
	return strings.TrimSuffix(filepath.Base(n.Path), ".md")
}

func cmdCheck(vault string) {
	notes := load(vault)
	names := map[string]bool{}
	total := 0
	for _, n := range notes {
		names[noteName(n)] = true
		total += len(n.Links)
	}
	red := 0
	for _, n := range notes {
		for _, l := range n.Links {
			if !names[l] {
				red++
			}
		}
	}
	fmt.Printf("notes %d | links %d | red %d\n", len(notes), total, red)
}

func cmdLint(vault string) {
	notes := load(vault)
	bad := 0
	for _, n := range notes {
		if strings.Contains(n.Path, "Sources") || strings.Contains(n.Content, "reborn-lint:ignore") {
			continue
		}
		for _, m := range reCallout.FindAllStringSubmatch(n.Content, -1) {
			if reHan.MatchString(m[1]) {
				fmt.Printf("[lint] non-English callout type: %s -> %s\n", n.Name, m[0])
				bad++
			}
		}
	}
	fmt.Printf("lint done, %d issue(s)\n", bad)
}

func cmdCompress(vault string) {
	notes := load(vault)
	failKW := []string{"Failed", "failed", "wrong", "Wrong"}
	type sc struct {
		n      Note
		score  int
		reason string
	}
	var list []sc
	for _, n := range notes {
		if strings.Contains(n.Path, "Meta") || strings.Contains(n.Path, "Comments") || noteName(n) == "Preface" {
			continue
		}
		score := 0
		var rs []string
		if strings.Contains(n.Content, "Proof") {
			score += 2
			rs = append(rs, "has-proof")
		}
		hasFail := false
		for _, k := range failKW {
			if strings.Contains(n.Content, k) {
				hasFail = true
			}
		}
		if !hasFail {
			score += 3
			rs = append(rs, "no-failure-narrative")
		}
		if len(n.Links) < 3 {
			score += 2
			rs = append(rs, "outlinks<3")
		}
		list = append(list, sc{n, score, strings.Join(rs, "; ")})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].score > list[j].score })
	fmt.Println("compress candidates (higher score = more urgent):")
	for i, s := range list {
		if i >= 10 {
			break
		}
		fmt.Printf("%2d. %s [%d] %s\n", i+1, s.n.Name, s.score, s.reason)
	}
}

func redLinks(vault string) []string {
	notes := load(vault)
	names := map[string]bool{}
	for _, n := range notes {
		names[noteName(n)] = true
	}
	set := map[string]bool{}
	for _, n := range notes {
		for _, l := range n.Links {
			if !names[l] {
				set[l] = true
			}
		}
	}
	var out []string
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func cmdTopics(vault string) {
	rl := redLinks(vault)
	fmt.Printf("topic candidates (red links, %d):\n", len(rl))
	for _, r := range rl {
		fmt.Println(" -", r)
	}
}

func cmdRecommend(vault string) {
	fmt.Println("recommend loop: topic -> retrieve from Sources -> bridge requirement -> 1 jump + 3 expand")
	fmt.Println("topics (red links):")
	for _, r := range redLinks(vault) {
		fmt.Println("  *", r)
	}
	var books []string
	filepath.Walk(filepath.Join(vault, "Sources"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(strings.ToLower(p), ".md") {
			books = append(books, strings.TrimSuffix(filepath.Base(p), ".md"))
		}
		return nil
	})
	fmt.Printf("library index (%d):\n", len(books))
	for _, b := range books {
		fmt.Println("  -", b)
	}
	fmt.Println("match by bridge requirement: max 1 jump + 3 expand per topic; unread is not debt.")
}

func cmdBooks(vault string) {
	p := filepath.Join(vault, "Reading", "books.csv")
	b, err := os.ReadFile(p)
	if err != nil {
		fmt.Println("Reading/books.csv not found (format: title,author,isbn,query)")
		return
	}
	for _, ln := range strings.Split(string(b), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		cols := strings.Split(ln, ",")
		if len(cols) < 4 {
			continue
		}
		fmt.Printf("---\ntitle: %s\nauthor: %s\nisbn: %s\nquery: %s\nPlease return: metadata check / sibling alternatives / chapter summary. Do NOT provide download links.\n",
			strings.TrimSpace(cols[0]), strings.TrimSpace(cols[1]), strings.TrimSpace(cols[2]), strings.TrimSpace(cols[3]))
	}
}