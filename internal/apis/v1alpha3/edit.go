package v1alpha3

// Edit is one change on one target: what shipping does beyond writing the forms of
// its holdings, and in what order.
type Edit struct {
	TypeMeta   `yaml:",inline"`
	ObjectMeta `yaml:",inline"`
	Spec       EditSpec `yaml:"spec"`
}

// EditSpec is the fields of an Edit.
type EditSpec struct {
	// Subject is what the change is called in the consumer, such as rancher-backup;
	// {subject} is the producer's config name when it is not given.
	Subject  string `yaml:"subject"`
	PreEdit  []Step `yaml:"preEdit"`
	PostEdit []Step `yaml:"postEdit"`
	// Action is the Edit's action, the write of its Holdings as one commit: the
	// strategy that adds to the write, its values and the commit's title, each
	// optional; nil when the Edit gives none, and the Holdings still write themselves.
	Action *StrategyRef `yaml:"action"`
	// Env is the environment every step and strategy of the Edit runs in for one
	// target: names to templates (templates.EnvVars).
	Env map[string]string `yaml:"env"`
}

// StrategyRef names a strategy and gives it its own values.
type StrategyRef struct {
	Name string           `yaml:"name"`
	With map[string]Value `yaml:"with"` // declared by the strategy
	// CommitTitle is the title of the strategy's commit, a template over the
	// Edit's context, in place of the one gero makes.
	CommitTitle string `yaml:"commitTitle"`
}

// Value is one of a strategy's values: a string, or a list of strings, each a
// template over the Edit's context. A string is a list of one.
type Value []string

// StrategyName is the name of the Edit's strategy, or empty.
func (s EditSpec) StrategyName() string {
	if s.Action == nil {
		return ""
	}
	return s.Action.Name
}
