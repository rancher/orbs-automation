package cmd

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rancher/orbs-automation/internal/bundle/bundletest"
	"github.com/rancher/orbs-automation/internal/platform/git/repo/repotest"
)

// Wiring only: the logic is tested in internal/cli/branchtags.
func TestRepoBuildTagsWiring(t *testing.T) {
	t.Chdir(t.TempDir()) // not inside any repository, so no tags

	t.Run("CI inputs", func(t *testing.T) {
		t.Setenv("GITHUB_REF", "refs/heads/release/v2.x")
		t.Setenv("GITHUB_SHA", "abcdef1234567890")

		stdout, _, err := execRoot(t, "repo", "build-tags")

		require.NoError(t, err)
		assert.Equal(t, "branch_tag=v2.x-head\nbranch_static_tag=v2.x-head-abcdef1\nprev_static_tag=\n", stdout)
	})

	t.Run("unsupported ref: message on stdout only, error returned", func(t *testing.T) {
		t.Setenv("GITHUB_REF", "refs/pull/12/merge")
		t.Setenv("GITHUB_SHA", "abcdef1")

		stdout, stderr, err := execRoot(t, "repo", "build-tags")

		assert.Error(t, err)
		assert.Contains(t, stdout, "unsupported branch pattern")
		assert.Empty(t, stderr)
	})

	t.Run("not a repository", func(t *testing.T) {
		t.Setenv("GITHUB_REF", "")
		t.Setenv("GITHUB_SHA", "")

		_, _, err := execRoot(t, "repo", "build-tags")

		assert.Error(t, err)
	})
}

// Wiring only: the logic is tested in internal/cli/prevreleasetag.
func TestRepoPrevReleaseTagWiring(t *testing.T) {
	dir, _ := repotest.NewMainRepo(t) // HEAD tagged main-1111111
	repotest.TagHead(t, dir, "v0.0.12-rc.5")
	repotest.TagHead(t, dir, "v0.0.12")
	t.Chdir(dir)

	t.Run("no argument: the highest SemVer tag on HEAD", func(t *testing.T) {
		stdout, _, err := execRoot(t, "repo", "prev-release-tag")

		require.NoError(t, err)
		assert.Equal(t, "prev_release_tag=v0.0.12\n", stdout)
	})

	t.Run("next tag given", func(t *testing.T) {
		stdout, _, err := execRoot(t, "repo", "prev-release-tag", "v0.0.13-rc.1")

		require.NoError(t, err)
		assert.Equal(t, "prev_release_tag=v0.0.12\n", stdout)
	})

	t.Run("next tag not SemVer", func(t *testing.T) {
		_, _, err := execRoot(t, "repo", "prev-release-tag", "main-2222222")

		assert.Error(t, err)
	})
}

// The command was called current-tags first, and a workflow may still say so.
func TestRepoBuildTagsIsStillReachableAsCurrentTags(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GITHUB_REF", "refs/heads/main")
	t.Setenv("GITHUB_SHA", "abcdef1234567890")

	stdout, _, err := execRoot(t, "repo", "current-tags")

	require.NoError(t, err)
	assert.Equal(t, "branch_tag=head\nbranch_static_tag=main-abcdef1\nprev_static_tag=\n", stdout)
}

func TestRepoCurrentTagsIsNotListedAmongTheCommands(t *testing.T) {
	stdout, _, err := execRoot(t, "repo", "--help")

	require.NoError(t, err)
	assert.Contains(t, stdout, "build-tags")
	assert.NotContains(t, stdout, "current-tags", "an old name is an alias, not a second command in the list")
}

// Wiring only: the logic is tested in internal/cli/repobranch.
func TestRepoBranchWiring(t *testing.T) {
	t.Run("takes a line and a name, with a project first when there is one", func(t *testing.T) {
		_, _, err := execRoot(t, "repo", "branch", "v2.15")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing <name> (got 1 argument, needs 2 or 3)")

		_, _, err = execRoot(t, "repo", "branch", "a", "b", "c", "d")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "too many arguments (got 4): takes at most [project] <line> <name>")
	})

	t.Run("outside any project it is the project that is missing, and nothing is printed", func(t *testing.T) {
		t.Chdir(t.TempDir())

		stdout, _, err := execRoot(t, "repo", "branch", "v2.15", "my-fix")

		require.Error(t, err)
		assert.NotContains(t, err.Error(), "unknown command")
		assert.Empty(t, stdout)
	})

	// Last: cobra keeps the help flag set on the command between runs.
	t.Run("the help says what it does and has --no-switch", func(t *testing.T) {
		stdout, _, err := execRoot(t, "repo", "branch", "--help")

		require.NoError(t, err)
		assert.Contains(t, stdout, "--no-switch")
		assert.Contains(t, stdout, "release line")
	})
}

// Wiring only: the logic is tested in internal/cli/repoclone.
func TestRepoCloneWiring(t *testing.T) {
	t.Run("needs project names or --all", func(t *testing.T) {
		_, _, err := execRoot(t, "repo", "clone")

		require.Error(t, err)
		assert.NotContains(t, err.Error(), "unknown command")
		assert.Contains(t, err.Error(), "--all")
	})

	t.Run("--all and names are not both taken", func(t *testing.T) {
		stdout, _, err := execRoot(t, "repo", "clone", "--all", "rancher")

		require.Error(t, err)
		assert.NotContains(t, err.Error(), "unknown command")
		assert.Empty(t, stdout)
	})

	t.Run("without a central config it says where it reads one and clones nothing", func(t *testing.T) {
		t.Chdir(t.TempDir())

		stdout, _, err := execRoot(t, "repo", "clone", "--into", t.TempDir(), "rancher")

		require.Error(t, err)
		assert.NotContains(t, err.Error(), "unknown command")
		assert.Contains(t, err.Error(), "central config")
		assert.Empty(t, stdout)
	})

	// Last: cobra keeps the help flag set on the command between runs.
	t.Run("the help has --all and --into", func(t *testing.T) {
		stdout, _, err := execRoot(t, "repo", "clone", "--help")

		require.NoError(t, err)
		assert.Contains(t, stdout, "--all")
		assert.Contains(t, stdout, "--into")
		assert.Contains(t, stdout, "GERO_REPOS_CLONE_ROOT")
	})
}

// Wiring only: the logic is tested in internal/cli/repolist.
func TestRepoListWiring(t *testing.T) {
	config := t.TempDir()
	for name, f := range bundletest.Config("alpha", "bravo") {
		require.NoError(t, writeFile(filepath.Join(config, name), f.Data))
	}

	t.Run("lists the projects of the config that have no clone, and succeeds", func(t *testing.T) {
		t.Chdir(t.TempDir())

		stdout, _, err := execRoot(t, "repo", "list", "--central-config-dir", config)

		require.NoError(t, err)
		assert.Contains(t, stdout, "Not cloned (2)\n  rancher/alpha\n  rancher/bravo\n")
		assert.Contains(t, stdout, "0 of 2 projects cloned")
	})

	t.Run("--json has the three lists", func(t *testing.T) {
		t.Chdir(t.TempDir())

		stdout, _, err := execRoot(t, "repo", "list", "--json", "--central-config-dir", config)

		require.NoError(t, err)
		assert.Contains(t, stdout, `"notCloned"`)
		assert.Contains(t, stdout, `"cloned": []`)
	})

	t.Run("takes no arguments", func(t *testing.T) {
		_, _, err := execRoot(t, "repo", "list", "alpha")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "too many arguments (got 1): takes none", "the command is there, and refuses the argument")
		assert.Contains(t, err.Error(), "Usage:\n  gero repo list")
	})

	t.Run("without any config it says where config is looked for", func(t *testing.T) {
		t.Chdir(t.TempDir())

		stdout, _, err := execRoot(t, "repo", "list")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "central config")
		assert.Empty(t, stdout)
	})

	// Last: cobra keeps the help flag set on the command between runs.
	t.Run("the help says it reads the disk and not the network", func(t *testing.T) {
		stdout, _, err := execRoot(t, "repo", "list", "--help")

		require.NoError(t, err)
		assert.Contains(t, stdout, "clone")
		assert.Contains(t, stdout, "config resolve repos")
	})
}

func TestRepoBackportWiring(t *testing.T) {
	t.Run("is a command of repo", func(t *testing.T) {
		stdout, _, err := execRoot(t, "repo", "backport", "--help")

		require.NoError(t, err)
		assert.Contains(t, stdout, "backport [project] <line>[,<line>...] <pr>[,<pr>...]")
		assert.Contains(t, stdout, "bundle")
		assert.Contains(t, stdout, "--no-push")
	})

	t.Run("the last argument must be a PR", func(t *testing.T) {
		_, _, err := execRoot(t, "repo", "backport", "bro", "v2.15")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a PR")
	})

	t.Run("a line and a PR are needed", func(t *testing.T) {
		_, _, err := execRoot(t, "repo", "backport", "123")

		require.Error(t, err)
	})
}

func TestBranchOptions(t *testing.T) {
	t.Run("switches to the new branch unless told not to", func(t *testing.T) {
		got := branchOptions([]string{"v2.15", "my-fix"}, false)

		assert.True(t, got.Switch)
	})

	t.Run("leaves the checkout alone with --no-switch", func(t *testing.T) {
		got := branchOptions([]string{"v2.15", "my-fix"}, true)

		assert.False(t, got.Switch)
	})

	t.Run("takes the project, the line and the name from the arguments", func(t *testing.T) {
		got := branchOptions([]string{"scc-operator", "main", "bump-deps"}, false)

		assert.Equal(t, "scc-operator", got.Project)
		assert.Equal(t, "main", got.Line)
		assert.Equal(t, "bump-deps", got.Name)
	})
}

func branchFlags(t *testing.T) *cobra.Command {
	t.Helper()
	cmd, _, err := newRootCmd().Find([]string{"repo", "branch"})
	require.NoError(t, err)
	return cmd
}

func TestRepoBranchHasNoSwitch(t *testing.T) {
	cmd := branchFlags(t)

	f := cmd.Flags().Lookup("no-switch")

	require.NotNil(t, f)
	assert.Equal(t, "false", f.DefValue)
	assert.Empty(t, f.Shorthand, "a negation has no letter")
	assert.Contains(t, cmd.LocalFlags().FlagUsages(), "--no-switch")
}

// --switch is what the flag was before the switch became the default, so it is
// still taken, and not listed.
func TestRepoBranchStillTakesSwitchAsAHiddenFlag(t *testing.T) {
	cmd := branchFlags(t)

	require.NoError(t, cmd.Flags().Parse([]string{"--switch"}))

	f := cmd.Flags().Lookup("switch")
	require.NotNil(t, f)
	assert.True(t, f.Hidden)
	assert.NotContains(t, cmd.LocalFlags().FlagUsages(), "--switch")
}

func TestRepoBranchSwitchAndNoSwitchExcludeEachOther(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := newRootCmd() // not rootCmd, which keeps the flags of the runs before
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"repo", "branch", "--switch", "--no-switch", "v2.15", "my-fix"})

	err := root.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "none of the others can be")
}
