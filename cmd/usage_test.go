package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runUsage runs args on a tree built now and returns stdout, stderr and the
// error the tree returned.
func runUsage(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := newRootCmd()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err = root.Execute()
	return out.String(), errOut.String(), err
}

func requireUsageError(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var ue *usageError
	require.True(t, errors.As(err, &ue), "want a usageError, got %T: %v", err, err)
	assert.Equal(t, 2, exitCode(err))
}

func TestUsageErrorOfAnArgumentShowsTheCompactBlock(t *testing.T) {
	_, stderr, err := runUsage(t, "repo", "branch", "feat-x")

	requireUsageError(t, err)
	assert.Equal(t, `missing <name> (got 1 argument, needs 2 or 3)

Make a branch off the upstream branch of a release line

Usage:
  gero repo branch [project] <line> <name> [flags]

Examples:
  # A branch off the v2.15 line of the project you are in
  gero repo branch v2.15 fix-cve

  # Of a named project, leaving your checkout where it is
  gero repo branch scc-operator v0.8 fix-cve --no-switch

Run 'gero repo branch --help' to see all flags and the full description.`, err.Error())
	assert.Equal(t, "Error: "+err.Error()+"\n", stderr, "printed once, with nothing else")
}

func TestUsageErrorBlockListsNoFlags(t *testing.T) {
	_, _, err := runUsage(t, "repo", "branch", "feat-x")

	requireUsageError(t, err)
	assert.NotContains(t, err.Error(), "say how to switch to the new branch", "the help of --no-switch")
	assert.NotContains(t, err.Error(), "Flags:")
	assert.NotContains(t, err.Error(), "Global Flags")
}

func TestUsageErrorOfTooManyArguments(t *testing.T) {
	_, _, err := runUsage(t, "repo", "status", "a", "b")

	requireUsageError(t, err)
	assert.Contains(t, err.Error(), "\n\nUsage:\n  gero repo status [name|owner/name] [flags]\n")
}

func TestUsageErrorOfAFlag(t *testing.T) {
	for name, args := range map[string][]string{
		"unknown flag":       {"repo", "status", "--bogus"},
		"flag with no value": {"repo", "clone", "--into"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := runUsage(t, args...)

			requireUsageError(t, err)
			assert.Contains(t, err.Error(), "\n\nUsage:\n  gero repo "+args[1]+" ")
			assert.Contains(t, err.Error(), "Run 'gero repo "+args[1]+" --help' to see all flags and the full description.")
		})
	}
}

func TestUsageErrorOfAWordUnderAParentIsNotTheHelpPage(t *testing.T) {
	stdout, _, err := runUsage(t, "repo", "tga")

	requireUsageError(t, err)
	assert.Empty(t, stdout, "the help page is not printed")
	msg := err.Error()
	assert.Contains(t, msg, `unknown command "tga" for "gero repo"`)
	assert.Contains(t, msg, "Did you mean this?\n\ttag\n")
	assert.Contains(t, msg, "Inspect version and tag facts for a repository")
	assert.Contains(t, msg, "\nAvailable Commands:\n")
	assert.Contains(t, msg, "\n  tag ")
	assert.Contains(t, msg, "Run 'gero repo --help' to see all flags and the full description.")
}

func TestUsageErrorOfAWordUnderTheRoot(t *testing.T) {
	_, _, err := runUsage(t, "rpeo")

	requireUsageError(t, err)
	assert.Contains(t, err.Error(), `unknown command "rpeo" for "gero"`)
	assert.Contains(t, err.Error(), "Did you mean this?\n\trepo\n")
}

func TestAParentAloneStillPrintsItsHelp(t *testing.T) {
	for _, args := range [][]string{{"repo"}, {}, {"repo", "--help"}} {
		stdout, _, err := runUsage(t, args...)

		require.NoError(t, err)
		assert.Contains(t, stdout, "Usage:\n  gero ")
		assert.Contains(t, stdout, " [command]\n")
		assert.NotContains(t, stdout, "[flags]\n", "a parent with no action has no usage line of its own")
	}
}

func TestUsageErrorInTheRepl(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out, errOut bytes.Buffer
	run := lineRunner(nil, bytes.NewReader(nil), &out, &errOut)

	err := runLine(t, run, "repo", "branch", "feat-x")

	requireUsageError(t, err)
	assert.Contains(t, err.Error(), "Usage:\n  gero repo branch [project] <line> <name> [flags]")
	assert.Empty(t, errOut.String(), "the REPL loop prints the error, once")
}

func TestExitCode(t *testing.T) {
	usage := &usageError{err: errors.New("bad"), text: "bad"}

	assert.Equal(t, 0, exitCode(nil))
	assert.Equal(t, 1, exitCode(errors.New("runtime")))
	assert.Equal(t, 2, exitCode(usage))
	assert.Equal(t, 2, exitCode(fmt.Errorf("wrapped: %w", usage)))
}

// Every command of the tree is covered by the walk, so a new command needs
// nothing of its own: its flag errors, what its Args refuses, and a stray word
// given to a parent are all usage errors.
func TestEveryCommandGivesUsageErrors(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := newRootCmd()
	many := make([]string, 20)
	for i := range many {
		many[i] = "zzz-not-an-argument"
	}
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		t.Run(c.CommandPath(), func(t *testing.T) {
			var ue *usageError
			flagErr := c.FlagErrorFunc()(c, errors.New("unknown flag: --zzz"))
			assert.True(t, errors.As(flagErr, &ue), "flag error: %v", flagErr)
			if c.Args != nil {
				if err := c.Args(c, many); err != nil {
					assert.True(t, errors.As(err, &ue), "args error: %v", err)
				}
			}
			if c.HasAvailableSubCommands() && c.Annotations[groupAnnotation] == "" {
				assert.Equal(t, "gero doctor", c.CommandPath(), "only a parent with an action of its own takes other words")
			}
			if c.Annotations[groupAnnotation] != "" {
				require.NotNil(t, c.Args, "a parent refuses a word that is not a subcommand")
				err := c.Args(c, []string{"zzz-not-a-command"})
				assert.True(t, errors.As(err, &ue), "unknown subcommand: %v", err)
			}
		})
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

func TestCompactUsageOfACommandWithExamples(t *testing.T) {
	c := &cobra.Command{Use: "thing <a>", Short: "Do a thing", Example: "  gero thing x", RunE: func(*cobra.Command, []string) error { return nil }}
	root := &cobra.Command{Use: "gero"}
	root.AddCommand(c)

	assert.Equal(t, `Do a thing

Usage:
  gero thing <a> [flags]

Examples:
  gero thing x

Run 'gero thing --help' to see all flags and the full description.`, compactUsage(c))
}

func TestNameArguments(t *testing.T) {
	cobraErr := errors.New("cobra's own words")
	for _, tc := range []struct {
		use  string
		args int
		want string
	}{
		{"branch [project] <line> <name>", 1, "missing <name> (got 1 argument, needs 2 or 3)"},
		{"branch [project] <line> <name>", 0, "missing <line>, <name> (got 0 arguments, needs 2 or 3)"},
		{"tag [project] <line> [tag]", 0, "missing <line> (got 0 arguments, needs 1 to 3)"},
		{"tag [project] <line> [tag]", 4, "too many arguments (got 4): takes at most [project] <line> [tag]"},
		{"cd <name|owner/name>", 0, "missing <name|owner/name> (got 0 arguments, needs 1)"},
		{"cd <name|owner/name>", 2, "too many arguments (got 2): takes at most <name|owner/name>"},
		{"list", 1, "too many arguments (got 1): takes none"},
		{"backport [project] <line>[,<line>...] <pr>[,<pr>...]", 1, "missing <pr> (got 1 argument, needs 2 or 3)"},
		{"clone <project...>", 0, "missing <project...> (got 0 arguments, needs at least 1)"},
		// What the Use line does not explain keeps cobra's words.
		{"clone [project...]", 30, "cobra's own words"},
		{"graph [d2|mindmap|er]", 1, "cobra's own words"},
		{"odd name-without-brackets", 0, "cobra's own words"},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.use, tc.args), func(t *testing.T) {
			c := &cobra.Command{Use: tc.use}

			err := nameArguments(c, make([]string, tc.args), cobraErr)

			assert.EqualError(t, err, tc.want)
			assert.ErrorIs(t, err, cobraErr, "cobra's error stays in the chain")
		})
	}
}

// No command of gero's requires a flag now, so a tree of its own has one.
func TestUsageErrorOfARequiredFlagLeftOut(t *testing.T) {
	root := &cobra.Command{Use: "gero", SilenceErrors: true, SilenceUsage: true}
	needs := &cobra.Command{Use: "needs", RunE: func(*cobra.Command, []string) error { return nil }}
	needs.Flags().String("out", "", "")
	_ = needs.MarkFlagRequired("out")
	root.AddCommand(needs)
	wrapUsageErrors(root)
	root.SetArgs([]string{"needs"})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	err := root.Execute()

	requireUsageError(t, err)
	assert.Contains(t, err.Error(), `required flag(s) "out" not set`)
	assert.Contains(t, err.Error(), "\n\nUsage:\n  gero needs ")
}

func TestWorkflowsRenderNeedsNoOut(t *testing.T) {
	render, _, err := newRootCmd().Find([]string{"workflows", "render"})
	require.NoError(t, err)

	assert.NotContains(t, render.Flags().Lookup("out").Annotations, cobra.BashCompOneRequiredFlag)
}

func TestWorkflowsSyncTakesTheFlagsOfAProposalAndTheConfigRef(t *testing.T) {
	sync, _, err := newRootCmd().Find([]string{"workflows", "sync"})
	require.NoError(t, err)

	assert.Equal(t, "sync [project] [line]", sync.Use)
	assert.Nil(t, sync.Flags().Lookup("line"), "the target is an argument, as render takes it")
	for _, name := range []string{"config-ref", "preview", "push-to", "yes", "non-interactive", "no-push", "refresh"} {
		assert.NotNil(t, sync.Flags().Lookup(name), name)
	}
	assert.NoError(t, sync.Args(sync, []string{"bro", "v2.15"}), "a project and its line")
	assert.Error(t, sync.Args(sync, []string{"a", "b", "c"}), "one line at most")
}

// cobra checks required flags and flag groups after a command's Args and outside
// its flag errors, so these are the cases a usageError could miss.
func TestUsageErrorOfTheFlagsACommandRequires(t *testing.T) {
	tests := map[string]struct {
		args []string
		want string
	}{
		"flags that exclude each other": {[]string{"repo", "tag", "v2.15", "--minor", "--major"}, "[major minor] were all set"},
		"no line, with the flag given":  {[]string{"workflows", "render", "--out", "x"}, "missing <line> (got 0 arguments, needs 1 or 2)"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, stderr, err := runUsage(t, tt.args...)

			requireUsageError(t, err)
			assert.Contains(t, err.Error(), tt.want)
			path := "gero " + tt.args[0] + " " + tt.args[1]
			assert.Contains(t, err.Error(), "\n\nUsage:\n  "+path+" ")
			assert.Contains(t, err.Error(), "Run '"+path+" --help' to see all flags and the full description.")
			assert.Equal(t, "Error: "+err.Error()+"\n", stderr, "printed once, with nothing else")
		})
	}
}
