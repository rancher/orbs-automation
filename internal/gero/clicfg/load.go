package clicfg

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/rancher/orbs-automation/internal/platform/config"
	"github.com/rancher/orbs-automation/internal/platform/templates"
)

// FlagLookup reports the value of the flag named name and whether it was set
// explicitly. cmd/ builds it over cobra, where set is Flags().Changed, so a
// flag's default never masks a lower layer.
type FlagLookup func(name string) (value string, set bool)

// Inputs are everything Load reads. Nothing else (no os.Getenv, no file system)
// is touched, so the loader is table-testable.
type Inputs struct {
	Flags        FlagLookup          // nil: no flags set
	Getenv       func(string) string // nil: empty environment
	UserFile     io.Reader           // nil: no user file
	UserFileName string              // used in error messages only
	Home         string              // expands a leading "~" in paths
	Facts        Facts               // what the process knows of its terminal
}

// scalar is a key that can come from a flag, the environment or the file.
type scalar struct {
	name     string // file key; flag and env names derive from it
	def      string
	path     bool // expand "~" and $VAR; file values must then be absolute
	validate func(string) error
	field    func(*Settings) *string
	fromFile func(*fileConfig) string
}

var scalars = []scalar{
	{
		name:     "centralConfigDir",
		path:     true,
		field:    func(s *Settings) *string { return &s.CentralConfigDir },
		fromFile: func(f *fileConfig) string { return f.CentralConfigDir },
	},
	{
		name:     "output",
		def:      OutputText,
		validate: validateOutput,
		field:    func(s *Settings) *string { return &s.Output },
		fromFile: func(f *fileConfig) string { return f.Output },
	},
	{
		// The template of the prompt of gero repl: a user-file key, repl.prompt, and
		// an environment variable, GERO_REPL_PROMPT. There is no flag, since a
		// prompt is not a per-invocation choice.
		name:     "repl.prompt",
		def:      DefaultReplPrompt,
		field:    func(s *Settings) *string { return &s.ReplPrompt },
		fromFile: func(f *fileConfig) string { return f.Repl.Prompt },
	},
	{
		name:     "color",
		def:      ColorAuto,
		validate: validateColor,
		field:    func(s *Settings) *string { return &s.Color },
		fromFile: func(f *fileConfig) string { return f.Color },
	},
	{
		// Flag and env only: -v and -vv map onto it in cmd/, and there is no
		// user-file key.
		name:     "log",
		def:      LogWarn,
		validate: validateLog,
		field:    func(s *Settings) *string { return &s.LogLevel },
		fromFile: func(*fileConfig) string { return "" },
	},
	{
		name:     "configSource",
		def:      ConfigSourceAuto,
		validate: validateConfigSource,
		field:    func(s *Settings) *string { return &s.ConfigSource },
		fromFile: func(f *fileConfig) string { return f.ConfigSource },
	},
	{
		name:     "bundleChannel",
		def:      BundleChannelAuto,
		validate: validateBundleChannel,
		field:    func(s *Settings) *string { return &s.BundleChannel },
		fromFile: func(f *fileConfig) string { return f.BundleChannel },
	},
	{
		// Flag and env only: a user file that pinned a bundle would fix every
		// command to one release.
		name:     "bundleFile",
		path:     true,
		field:    func(s *Settings) *string { return &s.BundleFile },
		fromFile: func(*fileConfig) string { return "" },
	},
	{
		name:     "upstream",
		field:    func(s *Settings) *string { return &s.Upstream },
		fromFile: func(f *fileConfig) string { return f.Upstream },
	},
	{
		name:     "team",
		def:      DefaultTeam,
		validate: validateTeam,
		field:    func(s *Settings) *string { return &s.Team },
		fromFile: func(f *fileConfig) string { return f.Team },
	},
}

func validateOutput(v string) error {
	if v != OutputText && v != OutputJSON && v != OutputEnv {
		return fmt.Errorf("must be %q, %q or %q, got %q", OutputText, OutputJSON, OutputEnv, v)
	}
	return nil
}

func validateColor(v string) error {
	if v != ColorAuto && v != ColorAlways && v != ColorNever {
		return fmt.Errorf("must be %q, %q or %q, got %q", ColorAuto, ColorAlways, ColorNever, v)
	}
	return nil
}

func validateConfigSource(v string) error {
	switch v {
	case ConfigSourceAuto, ConfigSourceDir, ConfigSourceBundle:
		return nil
	}
	return fmt.Errorf("must be %q, %q or %q, got %q", ConfigSourceAuto, ConfigSourceDir, ConfigSourceBundle, v)
}

func validateBundleChannel(v string) error {
	switch v {
	case BundleChannelAuto, BundleChannelStable, BundleChannelPrerelease:
		return nil
	}
	return fmt.Errorf("must be %q, %q or %q, got %q", BundleChannelAuto, BundleChannelStable, BundleChannelPrerelease, v)
}

var teamRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// validateTeam accepts a lowercase slug, which is what managedBy is, except
// shared: that names projects no team owns, so no team can be it.
func validateTeam(v string) error {
	switch {
	case v == TeamShared:
		return fmt.Errorf("%q is not a team: it names the projects every team may write into", v)
	case !teamRE.MatchString(v):
		return fmt.Errorf("must be a lowercase slug such as release-team, got %q", v)
	}
	return nil
}

func validateLog(v string) error {
	switch v {
	case LogDebug, LogInfo, LogWarn, LogError:
		return nil
	}
	return fmt.Errorf("must be %q, %q, %q or %q, got %q", LogDebug, LogInfo, LogWarn, LogError, v)
}

// Load resolves Settings. Precedence per key: flag, env, user file, default.
func Load(in Inputs) (Settings, error) {
	getenv := in.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	fc, warnings, err := decodeFile(in.UserFile, in.UserFileName)
	if err != nil {
		return Settings{}, err
	}
	s := Settings{sources: map[string]Source{}, Warnings: warnings}
	if s.CI, err = InCI(getenv); err != nil {
		return Settings{}, err
	}
	s.BotUser = getenv("GERO_BOT_USER")
	s.DefaultToken = getenv("GITHUB_TOKEN") != "" && (getenv("GH_TOKEN") == "" || getenv("GH_TOKEN") == getenv("GITHUB_TOKEN"))
	label := userFileLabel(in.UserFileName)
	// Record the file only when one was read: a name with no reader is where we
	// looked, not a file that was loaded. GERO_CONFIG is the one way to name it.
	if in.UserFile != nil {
		s.UserFile = in.UserFileName
	}
	s.sources["userFile"] = SourceDefault
	if getenv("GERO_CONFIG") != "" {
		s.sources["userFile"] = SourceEnv
	}

	for _, k := range scalars {
		v, src := k.def, SourceDefault
		if fv := k.fromFile(&fc); fv != "" {
			v, src = fv, SourceFile
		}
		if ev := getenv(EnvName(k.name)); ev != "" {
			v, src = ev, SourceEnv
		}
		if in.Flags != nil {
			if fv, set := in.Flags(FlagName(k.name)); set {
				v, src = fv, SourceFlag
			}
		}
		if k.path && src != SourceDefault {
			if v, err = expandPath(v, in.Home, getenv); err != nil {
				return Settings{}, fmt.Errorf("%s: %w", where(k.name, src, label), err)
			}
			if src == SourceFile && !filepath.IsAbs(v) {
				return Settings{}, fmt.Errorf("%s: path %q must be absolute", where(k.name, src, label), v)
			}
		}
		if k.validate != nil {
			if err := k.validate(v); err != nil {
				return Settings{}, fmt.Errorf("%s: %w", where(k.name, src, label), err)
			}
		}
		*k.field(&s) = v
		s.sources[k.name] = src
	}

	s.Terminal = ResolveTerminal(s.Color, getenv, in.Facts)

	if s.DryRun, s.sources["dryRun"], err = loadBool("dryRun", in.Flags, getenv, "dry-run"); err != nil {
		return Settings{}, err
	}
	// --yes is the same switch as --non-interactive.
	if s.NonInteractive, s.sources["nonInteractive"], err = loadBool("nonInteractive", in.Flags, getenv, "non-interactive", "yes"); err != nil {
		return Settings{}, err
	}
	// GERO_OFFLINE is read from the environment alone: a file that could turn the
	// network off would do it for every command.
	if s.Offline, s.sources["offline"], err = loadBool("offline", nil, getenv); err != nil {
		return Settings{}, err
	}
	if s.SignCommits, s.sources["signCommits"], err = loadSign("signCommits", fc.SignCommits, getenv); err != nil {
		return Settings{}, err
	}
	if s.SignTags, s.sources["signTags"], err = loadSign("signTags", fc.SignTags, getenv); err != nil {
		return Settings{}, err
	}

	if s.Refresh, s.sources["refresh"], err = loadRefresh(fc.Refresh, getenv, s.CI, label); err != nil {
		return Settings{}, err
	}

	s.Fork, s.GitHubUser, s.PushTo = fc.Fork, fc.GitHubUser, fc.PushTo
	if s.BranchPrefix, err = userBranchPrefix(fc.BranchPrefix); err != nil {
		return Settings{}, fmt.Errorf("%s: branchPrefix: %w", label, err)
	}
	if s.BranchPrefix != fc.BranchPrefix {
		s.Warnings = append(s.Warnings, fmt.Sprintf("%s: branchPrefix is written in {name}, which gero still reads here: write %q [%s]",
			userFileLabel(in.UserFileName), s.BranchPrefix, config.RuleBranchPrefixBraces))
	}
	if err := templates.Validate(s.BranchPrefix, templates.PrefixVars); err != nil {
		return Settings{}, fmt.Errorf("%s: branchPrefix: %w", label, err)
	}
	for _, v := range templates.PrefixRepeats(s.BranchPrefix) {
		s.Warnings = append(s.Warnings, fmt.Sprintf("%s: branchPrefix uses <%% %s %%>, which the key gero appends to the prefix says already: remove it [%s]",
			userFileLabel(in.UserFileName), v, config.RuleBranchPrefixRedundantVar))
	}
	if err := checkRole("pushTo", fc.PushTo); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", label, err)
	}
	for key, v := range map[string]string{"fork": fc.Fork, "githubUser": fc.GitHubUser, "branchPrefix": fc.BranchPrefix, "pushTo": fc.PushTo} {
		if v != "" {
			s.sources[key] = SourceFile
		}
	}
	if s.Repos, err = resolveRepos(fc.Repos, in.Home, getenv); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", label, err) // the repos keys exist only in the file
	}
	if s.Repos.CloneRoot != "" {
		s.sources["repos.cloneRoot"] = SourceFile
	}
	// repos.cloneRoot is the one repos key with an environment variable: gero repo
	// clone takes --into, then this, then the file (docs/specs/CLI_CONFIG.md).
	if ev := getenv(EnvName("repos.cloneRoot")); ev != "" {
		if s.Repos.CloneRoot, err = absPath(EnvName("repos.cloneRoot"), ev, in.Home, getenv); err != nil {
			return Settings{}, err
		}
		s.sources["repos.cloneRoot"] = SourceEnv
	}
	return s, nil
}

// flagValue reads a flag through the lookup, which may be nil.
func flagValue(flags FlagLookup, name string) (string, bool) {
	if flags == nil {
		return "", false
	}
	return flags(name)
}

// loadBool reads an on/off switch that is a flag (under any of flagNames) or an
// environment variable and never a user-file key: the last flag given, else the
// environment, else off. It says which layer decided. A file that could turn
// these on would silence every write or answer yes to every question.
func loadBool(key string, flags FlagLookup, getenv func(string) string, flagNames ...string) (bool, Source, error) {
	value, src := "", SourceDefault
	if v := getenv(EnvName(key)); v != "" {
		value, src = v, SourceEnv
	}
	for _, name := range flagNames {
		if v, set := flagValue(flags, name); set {
			value, src = v, SourceFlag
		}
	}
	if value == "" {
		return false, src, nil
	}
	on, err := strconv.ParseBool(value)
	if err != nil {
		return false, src, fmt.Errorf("%s: must be true or false, got %q", where(key, src, ""), value)
	}
	return on, src, nil
}

// loadSign reads a signing key: the user file's, beaten by the environment's.
// Neither set is nil, the default, which leaves it to git's own configuration.
func loadSign(key string, file *bool, getenv func(string) string) (*bool, Source, error) {
	on, src := file, SourceDefault
	if file != nil {
		src = SourceFile
	}
	if ev := getenv(EnvName(key)); ev != "" {
		v, err := strconv.ParseBool(ev)
		if err != nil {
			return nil, src, fmt.Errorf("%s: must be true or false, got %q", where(key, SourceEnv, ""), ev)
		}
		on, src = &v, SourceEnv
	}
	return on, src, nil
}

// loadRefresh reads the refresh mode: GERO_REFRESH, else the file, else the
// context's default, which is conflict in CI and off on a workstation. The flag
// is per command and is read by cmd/, over this.
func loadRefresh(file string, getenv func(string) string, ci bool, fileLabel string) (string, Source, error) {
	v, src := RefreshOff, SourceDefault
	if ci {
		v = RefreshConflict
	}
	if file != "" {
		v, src = file, SourceFile
	}
	if ev := getenv(EnvName("refresh")); ev != "" {
		v, src = ev, SourceEnv
	}
	switch v {
	case RefreshOff, RefreshConflict, RefreshStale, RefreshAlways:
		return v, src, nil
	}
	name := where("refresh", src, fileLabel)
	if src == SourceEnv {
		name = EnvName("refresh")
	}
	return "", src, fmt.Errorf("%s: must be %s, %s, %s or %s, got %q",
		name, RefreshOff, RefreshConflict, RefreshStale, RefreshAlways, v)
}

// where says what a rejected value came from, so the message sends the developer
// to the right place: the user file and key, or the key and the environment
// variable or flag that set it.
func where(key string, src Source, fileLabel string) string {
	if src == SourceFile {
		return fileLabel + ": " + key
	}
	return fmt.Sprintf("%s (from %s)", key, src)
}

// checkRole accepts an unset push target, and fork and upstream.
func checkRole(key, value string) error {
	if value != "" && value != "fork" && value != "upstream" {
		return fmt.Errorf("%s: %q is not fork or upstream", key, value)
	}
	return nil
}

var slugRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

func resolveRepos(r fileRepos, home string, getenv func(string) string) (Repos, error) {
	out := Repos{Overrides: map[string]RepoOverride{}, Paths: map[string]string{}}
	for _, dir := range r.Search {
		p, err := absPath("repos.search", dir, home, getenv)
		if err != nil {
			return Repos{}, err
		}
		out.Search = append(out.Search, p)
	}
	if r.CloneRoot != "" {
		p, err := absPath("repos.cloneRoot", r.CloneRoot, home, getenv)
		if err != nil {
			return Repos{}, err
		}
		out.CloneRoot = p
	}
	for slug, dir := range r.Paths {
		if !slugRE.MatchString(slug) {
			return Repos{}, fmt.Errorf("repos.paths: %q is not an owner/name slug", slug)
		}
		p, err := absPath("repos.paths."+slug, dir, home, getenv)
		if err != nil {
			return Repos{}, err
		}
		out.Paths[slug] = p
	}
	for slug, o := range r.Overrides {
		if !slugRE.MatchString(slug) {
			return Repos{}, fmt.Errorf("repos.overrides: %q is not an owner/name slug", slug)
		}
		if err := checkRole("repos.overrides."+slug+".pushTo", o.PushTo); err != nil {
			return Repos{}, err
		}
		out.Overrides[slug] = RepoOverride{Upstream: o.Upstream, PushTo: o.PushTo}
	}
	return out, nil
}

func absPath(key, p, home string, getenv func(string) string) (string, error) {
	p, err := expandPath(p, home, getenv)
	if err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("%s: path %q must be absolute", key, p)
	}
	return filepath.Clean(p), nil
}

// expandPath replaces a leading "~" with home and expands $VAR and ${VAR}.
func expandPath(p, home string, getenv func(string) string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home == "" {
			return "", fmt.Errorf("cannot expand %q: no home directory", p)
		}
		p = home + p[1:]
	}
	return os.Expand(p, getenv), nil
}

// EnvName derives the environment variable for a file key:
// centralConfigDir -> GERO_CENTRAL_CONFIG_DIR, repl.prompt -> GERO_REPL_PROMPT.
func EnvName(key string) string {
	return "GERO_" + strings.ToUpper(splitWords(key, '_'))
}

// FlagName derives the flag for a file key: centralConfigDir -> central-config-dir.
func FlagName(key string) string {
	return strings.ToLower(splitWords(key, '-'))
}

// splitWords puts sep between the words of a key: before a capital, and where a
// dot nests the key (repl.prompt).
func splitWords(key string, sep rune) string {
	var b strings.Builder
	for i, r := range key {
		switch {
		case r == '.':
			b.WriteRune(sep)
			continue
		case i > 0 && unicode.IsUpper(r):
			b.WriteRune(sep)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// userBranchPrefix is the user file's branchPrefix in the syntax every text is
// written in. The user file is the user's, not gero's, so a prefix still written in
// the brace syntax {name} is read and rewritten as <% name %>; one that already has
// a <% is taken as it is.
func userBranchPrefix(prefix string) (string, error) {
	if strings.Contains(prefix, "<%") {
		return prefix, nil
	}
	return templates.FromBraces(prefix)
}
