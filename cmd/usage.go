package cmd

import (
	"github.com/spf13/cobra"
)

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

// newUsageError wraps err, a usage mistake made on cmd, in a usageError.
func newUsageError(_ *cobra.Command, err error) error {
	return err
}

// compactUsage is the block shown under a usage error: the command's Short,
// its usage line, its Examples when it has some, the subcommands of a parent,
// and a hint to run --help. It lists no flags and no Long text.
func compactUsage(_ *cobra.Command) string {
	return ""
}

// wrapUsageErrors walks the tree under root so that every usage mistake is a
// usageError: each command's Args, the flag errors of every command, and a word
// given to a parent command that is not one of its subcommands.
func wrapUsageErrors(_ *cobra.Command) {}

// exitCode is the process exit code for err, the error the tree returned.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	return 1
}
