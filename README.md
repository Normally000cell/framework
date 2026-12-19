# Reborn Framework

Directory conventions, tooling, skills, and model integration for the Reborn
note-taking system. Companion private vault: **Reborn Canvas**.

Repo group: **Project Sky** — three repositories, one workflow.

| repo | visibility | content |
|---|---|---|
| `framework` (this) | public | tools, skills, config |
| `writings` | public | finished English pieces |
| `reborn-canvas` | private | full Obsidian vault + `Sources/` |

---

## Design philosophy

- **Nonlinear learning.** Subjects are multi-value tags. Connections live
  between notes, never inside folder hierarchies.
- **Say each thing once.** Rules are not duplicated across files.
- **What is maintained only by memory will be forgotten.** The compress
  system is the enforcement mechanism for this axiom.

---

## Quick start (5 minutes)

1. **Vault.** Open `C:/Project Sky/Reborn Canvas` as an Obsidian vault.
   Vault name: `Reborn Canvas`.
2. **Static tool.**
```

powershell -ExecutionPolicy Bypass -File ".\Tools\reborn.ps1" check

```
3. **Model-backed skill.** Start ollama (`ollama serve`) or set a DeepSeek
   API key, then:
```

powershell -ExecutionPolicy Bypass -File ".\Tools\reborn-ask.ps1" compress "Notes\MyNote.md"

```
4. **Read `skills/skill_compress.md`, `skill_review.md`, `skill_recommend.md`**
   before asking a model to do anything. Skills are the contract.

---

## Directory layout

```

framework/
skills/                the three model-facing protocols
.github/workflows/     CI
reborn.yaml            backend config (models, paths, rules)
reborn.go              static tool, Go source (builds the .exe)
reborn.ps1             static tool, PowerShell version (zero deps)
reborn-ask.ps1         model wrapper (reads yaml + skill + note, calls API)
README.md / LICENSE / CHANGELOG.md

Reborn Canvas/
Preface.md             axioms + rules (mixed CN/EN allowed)
Notes/                 atomic notes (English only)
Comments/              overview layer (English only; one-way: comment -> note)
Meta/                  AI-Failure-Cases.md, meta-level docs (mixed CN/EN allowed)
Sources/               books, lectures, PDFs (never pushed to public repos)
Reading/books.csv      acquisition ledger (title, author, isbn, query)
Tools/                 copies of reborn.ps1 / reborn-ask.ps1 / reborn.exe

```

---

## Tools

### `reborn.ps1` — static analysis (no model, no network)

| command | what it does |
|---|---|
| `check` | counts notes, wikilinks, red links |
| `lint` | flags non-English callout types |
| `compress` | ranks notes by compression priority |
| `topics` | lists red links (topic candidates) |
| `recommend` | prints topic list + `Sources/` index |
| `books` | prints DeepSeek prompt blocks for `Reading/books.csv` |

Run from the vault root (`Reborn Canvas/`). `-Vault <path>` overrides
the default `.`.

### `reborn-ask.ps1` — model wrapper

Reads `reborn.yaml`, loads one skill file, loads one note, calls the
configured model, prints the response.

```

reborn-ask.ps1 <skill> <note> [-Yaml <path>] [-Quiet]

skill:  compress | review | recommend
note:   path to a .md file

```

The script resolves `reborn.yaml` automatically (checks `framework/`
relative to itself, then parent dirs). `-Quiet` suppresses the header
lines (provider / skill / note).

---

## Skills

Each skill is a contract, not a hint. Read the file before using it.

- `skill_compress.md` — two targets (missing layer, bloat), ask only,
  never rewrite. Meta docs exempt.
- `skill_review.md` — tri-state annotation (ASSERT / PROBE / SHELVE),
  criterion first, minimum acceptable version.
- `skill_recommend.md` — topic loop, bridge requirement, 1 jump + 3 expand
  per topic, unread is not debt.

---

## Model backends

`reborn.yaml` holds the single switch. Change `model.*` to point at a
different backend; nothing else in the framework changes.

### Ollama (local)

```

ollama pull qwen3:4b
ollama serve      # runs on http://localhost:11434

```

`reborn.yaml`:

```yaml
model:
  provider: ollama
  base_url: "http://localhost:11434/v1"
  model: "qwen3:4b"
  api_key_env: ""
```

Any model listed by ollama list works. Larger models (14B+) handle
ASSERT-level review better; 4B is fine for compress-class work.

DeepSeek (cloud)

Set the API key once in PowerShell:

```powershell
$env:DEEPSEEK_API_KEY = "sk-..."
```

reborn.yaml:

```yaml
model:
  provider: deepseek
  base_url: "https://api.deepseek.com"
  model: "deepseek-chat"
  api_key_env: "DEEPSEEK_API_KEY"
```

Note: DeepSeek's base_url does not end in /v1 — the wrapper appends
/chat/completions only. If your provider expects /v1, include it in
base_url.

Any OpenAI-compatible endpoint

The wrapper POSTs to {base_url}/chat/completions with a standard
OpenAI chat payload. If your backend is compatible (vLLM, LM Studio,
LocalAI, llama.cpp server, OpenAI itself, etc.), it works.

```yaml
model:
  provider: openai
  base_url: "https://api.openai.com/v1"
  model: "gpt-4o-mini"
  api_key_env: "OPENAI_API_KEY"
```

For backends without auth, leave api_key_env: "". The wrapper omits the
Authorization header when the env var is empty or unset.

Switching backends

One edit to reborn.yaml. No code changes. No restarts. Every
reborn-ask.ps1 call reads the file fresh.

---

Language conventions

location language
Notes/, Comments/ English only
Preface.md, Meta/ mixed Chinese/English allowed
writings/ English only
skills/, tool output English
External publishing (Zhihu etc.) Chinese; not committed

Reason: math lives in English. Zhihu drafts stay outside the vault.
Chinese never enters Notes/ or writings/.

---

Common errors

reborn.ps1

symptom cause fix
cannot be loaded because running scripts is disabled missing -ExecutionPolicy Bypass re-run with the flag
.\Tools\reborn.ps1 : ... does not exist file is actually reborn.ps1.txt rename; show file extensions in Explorer
`notes 0 links 0 red 0`
garbled output console encoding chcp 65001 first

reborn-ask.ps1

symptom cause fix
Connection refused ollama not running ollama serve in another window
model '...' not found wrong model name ollama list, update yaml
404 base_url missing /v1 include /v1 for OpenAI-compatible endpoints
401 / 403 API key missing or invalid set the env var named in api_key_env
slow response large model, cold start wait; TimeoutSec is 600s

---

Fine-tuning stance

Do not fine-tune until Reborn Canvas/Meta/AI-Failure-Cases.md has at
least a handful of real entries. Fine-tuning without a failure-case eval
set only makes a model more confident, not more correct.

Skills + retrieval + failure cases first. Fine-tuning last.

---

License

Code: MIT. Text content: CC BY-SA 4.0.