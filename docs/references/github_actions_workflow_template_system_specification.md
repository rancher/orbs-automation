# GitHub Actions Workflow Template System Specification

**Status:** Draft  
**Target Language:** Go  
**Goal:** Define a clean, conflict-free template system API for rendering GitHub Actions (GHA) workflows (`.github/workflows/*.yml`) without clashing with native GHA syntax, YAML formatting rules, or embedded shell scripts.

---

## 1. Executive Summary

GitHub Actions workflows are not plain YAML files—they are a layered syntax consisting of **YAML structure**, **GitHub Actions expressions** (`${{ ... }}`), and **embedded shell/heredoc scripts**. A naive string-based template engine using default `{{ ... }}` delimiters risks silent corruption, confusing escaping rules, and broken indentation.

This specification indexes the GHA syntax surface, evaluates delimiter strategies, and proposes a Go template API that cleanly separates **render-time** evaluation (handled by the Go tool) from **workflow-time** evaluation (emitted verbatim for GitHub Actions).

---

## 2. GitHub Actions Syntax Surface Index

The following table catalogs every syntax layer present in a typical `.github/workflows/*.yml` file and identifies how it interacts with text templating engines.

| Syntax Layer | Token / Pattern | Example in Workflow | Collision / Risk Level | Failure Mode with Naive Templating |
| :--- | :--- | :--- | :--- | :--- |
| **GHA Expressions** | `${{ ... }}` | `${{ github.ref_name }}`<br>`${{ matrix.go }}`<br>`${{ fromJSON(steps.p.outputs.d) }}` | **High** | Collides with `{{ ... }}` delimiters in `text/template` or visual/parser confusion when `$` precedes `{{`. |
| **Workflow Commands** | `::cmd::` | `::group::Build`<br>`::error file=a.go::fail` | **Low** | Rarely collides with template delimiters, but sensitive to stray newlines injected by template control flow. |
| **YAML Block Scalars** | `\|`, `>`, `\|-`, `>-` | `run: \|`<br>`  echo "hi"` | **High** | Indentation-sensitive. Loop or conditional whitespace trimming (`{{-` / `-}}`) can shift spaces and break YAML parsing or heredocs. |
| **YAML Reserved Keys** | `on:`, `true`, `false`, `yes`, `no` | `on: [push]` | **Medium** | YAML 1.1 parsers may coerce unquoted `on` to boolean `true` if string templating strips quotes. |
| **Shell Variables** | `$VAR`, `${VAR}`, `$(cmd)` | `echo "${{ env.FOO }}-$BAR"` | **Medium** | Visually and syntactically close to `${{ ... }}` if the template engine also uses `$`-prefixed tokens. |
| **Shell Heredocs** | `<<'EOF' ... EOF` | `cat <<'EOF' > cfg.json` | **High** | Closing delimiter (`EOF`) must sit at exact block indentation with zero trailing spaces. |
| **Reusable Inputs / Secrets** | `${{ inputs.* }}`, `${{ secrets.* }}` | `token: ${{ secrets.GITHUB_TOKEN }}` | **High** | Must pass through *untouched* during render time so GitHub evaluates them at runtime. |

---

## 3. Delimiter Selection Analysis

Choosing the right outer delimiters for Go's `text/template` (via `tmpl.Delims(left, right)`) eliminates parsing ambiguity and reduces escaping boilerplate.

| Delimiter Pair | Verdict | Rationale |
| :--- | :--- | :--- |
| `{{` / `}}` | **Avoid** | Default Go delimiter. Directly overlaps with the `{{` inside GitHub's `${{ ... }}` syntax; causes parser confusion and poor readability. |
| `${{` / `}}` | **Reject** | Exact match with GHA expressions. Forces constant escaping for every runtime workflow expression. |
| `[[` / `]]` | **Recommended** | Visually distinct from YAML, shell, and `${{ ... }}`. Rarely appears in workflow expressions or shell scripts (except bash `[[ ... ]]` test brackets, which are usually inside `run:` blocks). |
| `<%` / `%>` | **Good Alternative** | Zero overlap with GHA expressions, YAML, or Bash `[[ ... ]]` conditionals. Slightly noisier visually than `[[ ]]`. |

**Decision:** Standardize on `[[` and `]]` as the default template delimiters, with a documented option to override to `<%` and `%>` for templates containing heavy Bash `[[ ... ]]` conditional logic.

---

## 4. Proposed Go Template System Architecture

Instead of treating an entire workflow purely as raw text, split rendering into two distinct concerns:

1. **Render-Time (Go Tool):** Resolves repository metadata, matrix lists, runner labels, feature flags, and reusable step composition.
2. **Workflow-Time (GitHub Actions):** Emits literal `${{ ... }}` expressions, secrets, and runtime variables verbatim.

### 4.1 Core API Design

```go
package ghatmpl

import (
	"bytes"
	"fmt"
	"text/template"
)

// Engine wraps Go's text/template with GHA-safe delimiters and helpers.
type Engine struct {
	leftDelim  string
	rightDelim string
	funcs      template.FuncMap
}

// New creates a template engine configured with GHA-safe defaults.
func New() *Engine {
	e := &Engine{
		leftDelim:  "[[",
		rightDelim: "]]",
	}
	e.funcs = defaultFuncMap()
	return e
}

// Render parses and executes a workflow template with strict missing-key checking.
func (e *Engine) Render(name, src string, data any) ([]byte, error) {
	tmpl, err := template.New(name).
		Delims(e.leftDelim, e.rightDelim).
		Option("missingkey=error").
		Funcs(e.funcs).
		Parse(src)
	if err != nil {
		return nil, fmt.Errorf("parse template %q: %w", name, err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("execute template %q: %w", name, err)
	}
	return buf.Bytes(), nil
}
```

### 4.2 Built-in Template Helper Functions

Providing small, typed helper functions keeps templates readable and prevents hand-typed escaping bugs:

| Helper | Output Example | Purpose |
| :--- | :--- | :--- |
| `expr "matrix.go"` | `${{ matrix.go }}` | Emits a valid GHA expression verbatim at workflow time. |
| `secret "GITHUB_TOKEN"` | `${{ secrets.GITHUB_TOKEN }}` | Explicit helper for workflow secrets. |
| `input "version"` | `${{ inputs.version }}` | Explicit helper for `workflow_call` / `workflow_dispatch` inputs. |
| `indent 8 .Script` | Indents every line by 8 spaces | Safely embeds multi-line shell scripts or heredocs inside `run: \|` blocks without breaking YAML indentation. |
| `toYAML .Matrix` | Marshaled YAML snippet | Serializes Go structs/slices directly to clean YAML rather than manually looping over keys. |

```go
func defaultFuncMap() template.FuncMap {
	return template.FuncMap{
		"expr": func(s string) string {
			return fmt.Sprintf("${{ %s }}", s)
		},
		"secret": func(name string) string {
			return fmt.Sprintf("${{ secrets.%s }}", name)
		},
		"input": func(name string) string {
			return fmt.Sprintf("${{ inputs.%s }}", name)
		},
	}
}
```

---

## 5. Example Template Usage

With `[[` / `]]` delimiters and the helper functions, render-time logic and workflow-time expressions are immediately distinguishable:

```yaml
name: [[ .WorkflowName ]]

on:
  push:
    branches: [[ toYAML .Branches ]]

jobs:
  test:
    runs-on: [[ .Runner ]]
    strategy:
      matrix:
        go: [[ toYAML .GoVersions ]]
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: [[ expr "matrix.go" ]]
      - name: Run Tests
        env:
          GITHUB_TOKEN: [[ secret "GITHUB_TOKEN" ]]
        run: |
          go test ./...
```

---

## 6. Post-Render Validation Guardrails

To guarantee that template changes never emit broken workflows, the rendering pipeline should enforce the following checks before writing `.github/workflows/*.yml`:

1. **Strict Key Checking:** Always execute with `Option("missingkey=error")` so typos in render-time data fail fast instead of emitting `<no value>`.
2. **YAML Round-Trip Parse:** Parse the rendered `[]byte` using `gopkg.in/yaml.v3` to catch broken indentation, invalid block scalars, or malformed quotes immediately.
3. **Golden File Testing:** Maintain snapshot tests covering edge cases—empty slices, strings containing booleans (`"on"`, `"yes"`), multi-line `run:` scripts with `EOF` heredocs, and nested `${{ fromJSON(...) }}` expressions.