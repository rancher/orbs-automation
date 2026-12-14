package v1alpha2

// Command is a program or script path with its arguments, written as one string
// or a list. It is never split like a shell command line.
type Command []string

// Step is a program, or a strategy, run around an edit, optionally only for a
// range of lines. It is one or the other.
type Step struct {
	Run Command `yaml:"run"`
	// Strategy is a rule in code run at this point, in a preEdit step only.
	Strategy *StrategyRef `yaml:"strategy"`
	Since    string       `yaml:"since"`
	Until    string       `yaml:"until"`
	From     string       `yaml:"from"` // where the program comes from
}
