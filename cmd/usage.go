package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// groupAnnotation marks a parent command that has no action of its own: the
// walk gives it one that prints its help, so that the command is runnable and
// cobra checks its Args, which refuse a word that is not a subcommand.
const groupAnnotation = "gero/usage-group"

// usageError is a command used wrong: a missing or extra argument, an unknown
// flag or subcommand. Its text is the cause followed by the compact usage block
// of the command, so whatever prints the error (Execute, the REPL loop) shows
// both. It is what maps to exit 2 (docs/specs/CLI_FRAMEWORK.md#usage-errors).
type usageError struct {
	err  error
	text string
}

func (e *usageError) Error() string { return e.text }

func (e *usageError) Unwrap() error { return e.err }

// newUsageError wraps err, a usage mistake made on cmd, in a usageError. It is
// nil for a nil err, and an err that already is one is returned as it is.
func newUsageError(cmd *cobra.Command, err error) error {
	if err == nil {
		return nil
	}
	var ue *usageError
	if errors.As(err, &ue) {
		return err
	}
	return &usageError{err: err, text: err.Error() + "\n\n" + compactUsage(cmd)}
}

// compactUsage is the block shown under a usage error: the command's Short,
// its usage line, its Examples when it has some, the subcommands of a parent,
// and a hint to run --help. It lists no flags and no Long text.
func compactUsage(cmd *cobra.Command) string {
	// cobra adds --help when the command runs; adding it here too makes the
	// usage line the one --help shows.
	cmd.InitDefaultHelpFlag()
	var b strings.Builder
	if cmd.Short != "" {
		b.WriteString(cmd.Short + "\n\n")
	}
	b.WriteString("Usage:\n")
	if cmd.Runnable() && cmd.Annotations[groupAnnotation] == "" {
		fmt.Fprintf(&b, "  %s\n", cmd.UseLine())
	}
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(&b, "  %s [command]\n", cmd.CommandPath())
	}
	if cmd.HasExample() {
		fmt.Fprintf(&b, "\nExamples:\n%s\n", strings.TrimRight(cmd.Example, "\n"))
	}
	if cmd.HasAvailableSubCommands() {
		b.WriteString("\nAvailable Commands:\n")
		for _, sub := range cmd.Commands() {
			if sub.IsAvailableCommand() {
				fmt.Fprintf(&b, "  %-*s %s\n", sub.NamePadding(), sub.Name(), sub.Short)
			}
		}
	}
	fmt.Fprintf(&b, "\nRun '%s --help' to see all flags and the full description.", cmd.CommandPath())
	return b.String()
}

// wrapUsageErrors walks the tree under root so that every usage mistake is a
// usageError: each command's Args, the flag errors of every command, and a word
// given to a parent command that is not one of its subcommands.
func wrapUsageErrors(root *cobra.Command) {
	// cobra asks the nearest command that has one, so the root's covers all.
	root.SetFlagErrorFunc(newUsageError)
	// The action a parent is given below makes it runnable, which would add
	// "gero repo [flags]" to its help: only "gero repo [command]" is.
	root.SetUsageTemplate(strings.Replace(root.UsageTemplate(), "Usage:{{if .Runnable}}",
		`Usage:{{if and .Runnable (not (index .Annotations "`+groupAnnotation+`"))}}`, 1))
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		// A parent with an action of its own (gero doctor) keeps the
		// arguments it takes.
		if c.HasSubCommands() && !c.Runnable() {
			if c.Annotations == nil {
				c.Annotations = map[string]string{}
			}
			c.Annotations[groupAnnotation] = "true"
			c.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
			if c.Args == nil {
				c.Args = unknownSubcommand
			}
		}
		args := c.Args
		if args == nil {
			args = cobra.ArbitraryArgs // what cobra checks a command with none against
		}
		c.Args = func(cmd *cobra.Command, a []string) error {
			err := args(cmd, a)
			// A parent's error is about a subcommand, not an argument.
			if err != nil && cmd.Annotations[groupAnnotation] == "" {
				err = nameArguments(cmd, a, err)
			}
			if err == nil {
				// cobra checks these itself only after the pre-run hooks, and
				// returns what they say as it is, outside the flag errors.
				err = cmd.ValidateRequiredFlags()
			}
			if err == nil {
				err = cmd.ValidateFlagGroups()
			}
			return newUsageError(cmd, err)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

// nameArguments is err, what cmd's Args said of args, said with the names of
// the arguments of cmd's Use line: <x> is required, [x] optional, and ... in
// the name repeats it. It names the required arguments that are missing, from
// the end, or says how many cmd takes at most. A Use line that does not read
// that way, or counts that do not explain err, leave err as it is.
func nameArguments(cmd *cobra.Command, args []string, err error) error {
	words := strings.Fields(cmd.Use)
	if len(words) == 0 {
		return err
	}
	words = words[1:]
	var required []string
	maxArgs := len(words)
	for _, w := range words {
		name, ok := argumentName(w)
		if !ok {
			return err
		}
		if strings.Contains(name, "...") {
			maxArgs = -1
		}
		if name[0] == '<' {
			required = append(required, name)
		}
	}
	minArgs, n := len(required), len(args)
	switch {
	case n < minArgs:
		missing := strings.Join(required[n:], ", ")
		return &namedArgsError{err: err, text: fmt.Sprintf("missing %s (got %s, needs %s)",
			missing, countArguments(n), argumentRange(minArgs, maxArgs))}
	case maxArgs >= 0 && n > maxArgs:
		takes := "none"
		if maxArgs > 0 {
			takes = "at most " + strings.Join(words, " ")
		}
		return &namedArgsError{err: err, text: fmt.Sprintf("too many arguments (got %d): takes %s", n, takes)}
	}
	return err
}

// namedArgsError is cobra's argument error said with the names of the Use line.
type namedArgsError struct {
	err  error
	text string
}

func (e *namedArgsError) Error() string { return e.text }

func (e *namedArgsError) Unwrap() error { return e.err }

// argumentName is the name a word of a Use line gives its argument: the
// leading <...> or [...] group, so <line>[,<line>...] is <line>. It is false
// for a word that does not start with one.
func argumentName(word string) (string, bool) {
	closer := map[byte]byte{'<': '>', '[': ']'}[word[0]]
	if closer == 0 {
		return "", false
	}
	end := strings.IndexByte(word, closer)
	if end < 0 {
		return "", false
	}
	return word[:end+1], true
}

// countArguments is "1 argument" or "n arguments".
func countArguments(n int) string {
	if n == 1 {
		return "1 argument"
	}
	return fmt.Sprintf("%d arguments", n)
}

// argumentRange says how many arguments a command takes, from minArgs to
// maxArgs, which is negative when there is no limit.
func argumentRange(minArgs, maxArgs int) string {
	switch {
	case maxArgs < 0:
		return fmt.Sprintf("at least %d", minArgs)
	case maxArgs == minArgs:
		return strconv.Itoa(minArgs)
	case maxArgs == minArgs+1:
		return fmt.Sprintf("%d or %d", minArgs, maxArgs)
	default:
		return fmt.Sprintf("%d to %d", minArgs, maxArgs)
	}
}

// unknownSubcommand is the Args of a parent command: it takes no word but the
// name of a subcommand, which cobra has already moved to, and suggests the
// subcommands whose names are close.
func unknownSubcommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
	// cobra sets the distance only on its own path, the root's.
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2
	}
	if suggestions := cmd.SuggestionsFor(args[0]); !cmd.DisableSuggestions && len(suggestions) > 0 {
		msg += "\n\nDid you mean this?\n\t" + strings.Join(suggestions, "\n\t")
	}
	return errors.New(msg)
}

// exitCode is the process exit code for err, the error the tree returned: 2
// for a usage error, else 1 (docs/specs/CLI_FRAMEWORK.md#4-exit-codes).
func exitCode(err error) int {
	var ue *usageError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ue):
		return 2
	default:
		return 1
	}
}
