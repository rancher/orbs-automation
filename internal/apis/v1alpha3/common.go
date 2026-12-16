package v1alpha3

// Command is a program or script path with its arguments, written as one string
// or a list. It is never split like a shell command line.
type Command []string

// Step is one thing done around an edit, optionally only for a range of lines: a
// program, or in preEdit a strategy, a load or a compute. It is one of them.
type Step struct {
	Run Command `yaml:"run"`
	// Strategy is a rule in code run at this point, in a preEdit step only.
	Strategy *StrategyRef `yaml:"strategy"`
	// Load puts what a holding holds now into the Edit's context, in preEdit only.
	Load *LoadStep `yaml:"load"`
	// Compute works out the value of an ownVersion holding, in preEdit only.
	Compute *ComputeStep `yaml:"compute"`
	Since   string       `yaml:"since"`
	Until   string       `yaml:"until"`
	From    string       `yaml:"from"` // where the program comes from
	// CommitTitle is the title of the commit after a run step, a template over the
	// Edit's context, in place of the one gero makes.
	CommitTitle string `yaml:"commitTitle"`
	// JoinNext makes no commit after the step: what it changed goes into the next
	// commit made.
	JoinNext bool `yaml:"joinNext"`
}

// LoadStep names what a holding holds on the branch now.
type LoadStep struct {
	Holding string `yaml:"holding"`
	As      string `yaml:"as"` // the name the value has in the context
}

// ComputeStep works out the value the action writes to an ownVersion holding,
// with a named rule over values of the context.
type ComputeStep struct {
	Holding string `yaml:"holding"` // the ownVersion holding the value is for
	Rule    string `yaml:"rule"`
	As      string `yaml:"as"` // the name the value has in the context
	// Inputs are the rule's own inputs, written beside the fields above, each a
	// template over the context.
	Inputs map[string]string `yaml:",inline"`
}
