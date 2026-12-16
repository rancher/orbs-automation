package v1alpha3

// Command is a program or script path with its arguments, written as one string
// or a list. It is never split like a shell command line.
type Command []string

// Step is one thing done around an edit, optionally only for a range of lines: a
// program or a strategy. It is one of them.
type Step struct {
	Run Command `yaml:"run"`
	// Strategy is a rule in code run at this point, in a preEdit step only.
	Strategy *StrategyRef `yaml:"strategy"`
	// Uses runs a composite Step at this point.
	Uses  *UsesRef `yaml:"uses"`
	Since string   `yaml:"since"`
	Until string   `yaml:"until"`
	From  string   `yaml:"from"` // where the program comes from
	// CommitTitle is the title of the commit after a run step, a template over the
	// Edit's context, in place of the one gero makes.
	CommitTitle string `yaml:"commitTitle"`
	// JoinNext makes no commit after the step: what it changed goes into the next
	// commit made.
	JoinNext bool `yaml:"joinNext"`
}
