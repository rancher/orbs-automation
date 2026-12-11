package clicfg

import "os"

// Source says which layer a Settings value came from.
type Source int

// The layers, lowest precedence first.
const (
	SourceDefault Source = iota
	SourceFile
	SourceEnv
	SourceFlag
)

func (s Source) String() string {
	switch s {
	case SourceFile:
		return "file"
	case SourceEnv:
		return "env"
	case SourceFlag:
		return "flag"
	default:
		return "default"
	}
}

// Output formats.
const (
	OutputText = "text"
	OutputJSON = "json"
	OutputEnv  = "env" // KEY=value lines for $GITHUB_OUTPUT and $GITHUB_ENV
)

// Where the central config comes from (docs/specs/CLI_CONFIG.md).
// The refresh modes, as refresh, GERO_REFRESH and --refresh write them
// (docs/specs/PUSH_TO_REPO.md#the-refresh-mode).
const (
	RefreshOff      = "off"      // rebuild no open PR; a workstation's default
	RefreshConflict = "conflict" // rebuild those that no longer merge; CI's default
	RefreshStale    = "stale"    // rebuild those whose base has moved
	RefreshAlways   = "always"   // rebuild every one; --refresh alone
)

const (
	ConfigSourceAuto   = "auto"   // a local source if one is named, else the bundle
	ConfigSourceDir    = "dir"    // a local source only
	ConfigSourceBundle = "bundle" // the bundle of the release, whatever is local
)

// Which releases the central bundle may come from.
const (
	BundleChannelAuto       = "auto"       // what the running gero is: a pre-release reads pre-releases
	BundleChannelStable     = "stable"     // stable releases only
	BundleChannelPrerelease = "prerelease" // the newest release, a pre-release or not
)

// The active team context (docs/specs/CLI_CONFIG.md).
const (
	DefaultTeam = "orbs" // the team gero works for when none is set
	// TeamShared is the managedBy of a project no team owns and every team may write
	// into. It is a sentinel and never a team, so it cannot be the active team.
	TeamShared = "shared"
)

// Log levels, lowest verbosity last.
const (
	LogDebug = "debug"
	LogInfo  = "info"
	LogWarn  = "warn"
	LogError = "error"
)

// RepoOverride holds per-repo settings from repos.overrides.
type RepoOverride struct {
	Upstream string
	PushTo   string // fork or upstream: where branches for this repo are pushed
}

// Repos locates local clones of the repositories named in the central config.
type Repos struct {
	Search    []string                // directories scanned for clones that exist
	CloneRoot string                  // where new clones go, as <root>/<name>; never taken from Search
	Paths     map[string]string       // slug (owner/name) to clone path
	Overrides map[string]RepoOverride // slug to per-repo settings
}

// MissingSearch is the repos.search entries that are not an existing directory.
// The scan skips them without a word, so a typo in one hides every clone under it.
func (r Repos) MissingSearch() []string {
	var out []string
	for _, dir := range r.Search {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			out = append(out, dir)
		}
	}
	return out
}

// Settings is the resolved CLI config. Treat it as read-only and pass it down by
// value.
type Settings struct {
	CentralConfigDir string // central application config directory
	Output           string // OutputText or OutputJSON
	Color            string // ColorAuto, ColorAlways or ColorNever
	Terminal         Terminal
	// ReplPrompt is the template of the prompt of gero repl, repl.prompt in the
	// user file. It is checked when the REPL starts and not here, so a bad one
	// breaks the REPL and no other command.
	ReplPrompt string
	LogLevel   string // LogDebug, LogInfo, LogWarn or LogError
	Upstream   string // remote treated as the real source
	// Team is the active team context gero works in when run: a project is owned
	// when its managedBy is this team. It is team, GERO_TEAM or --team, and orbs
	// when none is set.
	Team         string
	Fork         string // remote holding the developer's fork
	GitHubUser   string
	BranchPrefix string
	PushTo       string // fork or upstream: where branches are pushed, unless a repo or the flag says
	// Refresh is refresh in the user file or GERO_REFRESH, else the context's
	// default: RefreshOff on a workstation and RefreshConflict in CI. It is the
	// default of a write command's --refresh, which cmd/ reads and which beats it.
	Refresh  string
	Repos    Repos
	UserFile string // path of the user file that was loaded; empty when none applied
	// Warnings are what was wrong with the user file and did not stop it loading,
	// such as a key gero does not know, each naming the file and the line.
	Warnings []string
	CI       bool   // the process runs in CI rather than on a workstation
	BotUser  string // GERO_BOT_USER: the bot's login, from the workflow; env only
	// DryRun is --dry-run or GERO_DRY_RUN: a command that writes computes and
	// prints what it would do, and changes nothing. There is no user-file key, so
	// it is never on without being asked for in the invocation.
	DryRun bool
	// NonInteractive is --non-interactive (or --yes) or GERO_NON_INTERACTIVE: a
	// write command goes on without asking its one question. There is no
	// user-file key, so it is never on without being asked for in the invocation.
	NonInteractive bool
	// GeroVersion is the running gero's release, such as v0.5.0 or "dev", set by
	// cmd/ and never by a file or the environment. Empty means no release context:
	// the central config bundle is not looked for (docs/specs/CENTRAL_BUNDLE.md).
	GeroVersion string
	// ConfigSource is configSource, GERO_CONFIG_SOURCE or --config-source:
	// ConfigSourceAuto, ConfigSourceDir or ConfigSourceBundle.
	ConfigSource string
	// BundleChannel is bundleChannel, GERO_BUNDLE_CHANNEL or --bundle-channel:
	// BundleChannelAuto, BundleChannelStable or BundleChannelPrerelease.
	BundleChannel string
	// BundleFile is --bundle-file or GERO_BUNDLE_FILE: one bundle file, downloaded
	// by hand, that is the central config whatever else is set. There is no
	// user-file key, so a file cannot fix every command to one release.
	BundleFile string
	// Offline is GERO_OFFLINE: a command makes no request to the network where it
	// has a local way, and the central config bundle is read from the cache only.
	// There is no user-file key, so it is never on without being asked for.
	Offline bool
	// SignCommits is signCommits in the user file or GERO_SIGN_COMMITS: whether the
	// commits a command makes are signed by git, with the engineer's own key. Nil
	// when neither is set, which leaves it to git's own configuration
	// (commit.gpgSign).
	SignCommits *bool
	// SignTags is signTags in the user file or GERO_SIGN_TAGS: the same for the tags
	// a command makes. Nil leaves it to git's own configuration (tag.gpgSign and
	// tag.forceSignAnnotated).
	SignTags *bool
	// DefaultToken is true when the token in the environment is the workflow's
	// default GITHUB_TOKEN: GITHUB_TOKEN is set and GH_TOKEN is unset or equal
	// to it. Only the fact is kept, never a token.
	DefaultToken bool

	sources map[string]Source
}

// Source reports the layer key (a user-file key such as "centralConfigDir") came from.
// Keys that only exist in the file report SourceFile when set.
func (s Settings) Source(key string) Source {
	return s.sources[key]
}

// DefaultBranchPrefix is the branch prefix to use when neither the user's
// branchPrefix nor the project's says one: the GitHub login and a slash. It is
// empty when there is no login.
func (s Settings) DefaultBranchPrefix() string {
	if s.GitHubUser == "" {
		return ""
	}
	return s.GitHubUser + "/"
}
