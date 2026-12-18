package templates

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ctxKey struct{}

var resolverCtx = context.WithValue(context.Background(), ctxKey{}, "the caller's")

// fakeResolvers answer from fixed lists, and record the calls they get and
// check the context they are given.
func fakeResolvers(calls *[]Call) Resolvers {
	record := func(answers map[string]string) Resolver {
		return func(ctx context.Context, c Call) (Value, error) {
			*calls = append(*calls, c)
			if ctx.Value(ctxKey{}) != "the caller's" {
				return Value{}, errors.New("not the caller's context")
			}
			if v, ok := answers[c.Value]; ok {
				return Value{Text: v}, nil
			}
			return Value{}, errors.New("no release for " + c.Value)
		}
	}
	return Resolvers{
		ResolverK3s:    record(map[string]string{"1.35": "v1.35.9+k3s1", "1.37": "v1.37.1+k3s1"}),
		ResolverAction: record(map[string]string{"actions/checkout@v7": "actions/checkout@abc # v7.0.1"}),
	}
}

var resolverVars = map[string]string{"k8sMin": "1.35", "k8sMax": "1.37", "line": "v2.16"}

func TestRenderWithResolvesEachCall(t *testing.T) {
	tests := []struct {
		name, text, want string
		calls            []Call
	}{
		{"a name as the input", "<% k3s:$k8sMin %>", "v1.35.9+k3s1", []Call{{ResolverK3s, "$k8sMin", "1.35"}}},
		{"a literal as the input", "<% k3s:1.37 %>", "v1.37.1+k3s1", []Call{{ResolverK3s, "1.37", "1.37"}}},
		{"two calls", `'["<% k3s:$k8sMin %>", "<% k3s:$k8sMax %>"]'`, `'["v1.35.9+k3s1", "v1.37.1+k3s1"]'`,
			[]Call{{ResolverK3s, "$k8sMin", "1.35"}, {ResolverK3s, "$k8sMax", "1.37"}}},
		{"modifiers respell what it resolved", "<% k3s:$k8sMin|replaceall:+=- %>", "v1.35.9-k3s1", []Call{{ResolverK3s, "$k8sMin", "1.35"}}},
		{"an action", "uses: <% action:actions/checkout@v7 %>", "uses: actions/checkout@abc # v7.0.1", []Call{{ResolverAction, "actions/checkout@v7", "actions/checkout@v7"}}},
		{"spaces inside are optional", "<%k3s:$k8sMin%>", "v1.35.9+k3s1", []Call{{ResolverK3s, "$k8sMin", "1.35"}}},
		{"a text with no resolver asks nothing", "<% line %>", "v2.16", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []Call

			got, _, err := RenderWith(resolverCtx, tt.text, resolverVars, nil, fakeResolvers(&calls))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.calls, calls)
		})
	}
}

func TestPlaceholdersListTheNamesAResolverReads(t *testing.T) {
	got, err := Placeholders("<% k3s:$k8sMin %> <% line %> <% action:actions/checkout@v7 %> <% k3s:$k8sMin %>")

	require.NoError(t, err)
	assert.Equal(t, []string{"k8sMin", "line"}, got)
}

func TestRenderWithErrors(t *testing.T) {
	tests := map[string]struct {
		text      string
		resolvers bool
		want      string
	}{
		"the resolver's own error is kept": {"<% k3s:1.30 %>", true, "no release for 1.30"},
		"a resolver with no function":      {"<% k3s:1.35 %>", false, "k3s"},
		"a name whose value it refuses":    {"<% k3s:$line %>", true, "line is v2.16, not a Kubernetes minor such as 1.34"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var calls []Call
			resolvers := fakeResolvers(&calls)
			if !tt.resolvers {
				resolvers = nil
			}

			_, _, err := RenderWith(resolverCtx, tt.text, resolverVars, nil, resolvers)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestValidateWithChecksEachCall(t *testing.T) {
	names := []string{"k8sMin", "line"}
	all := []string{ResolverAction, ResolverK3s}

	for _, ok := range []string{"<% k3s:$k8sMin %>", "<% k3s:1.34 %>", "<% action:actions/checkout@v7 %>", "<% action:rancher/ecm-distro-tools/actions/publish-image@v0 %>"} {
		assert.NoError(t, ValidateWith(ok, names, all), ok)
	}
	tests := map[string]struct {
		text      string
		resolvers []string
		want      string
	}{
		"a resolver the place does not allow": {"<% k3s:1.34 %>", []string{ResolverAction}, "resolver k3s cannot be used here: use one of action"},
		"a place with no resolvers":           {"<% k3s:1.34 %>", nil, "this text has no resolvers"},
		"an unknown resolver":                 {"<% nope:x %>", all, `unknown resolver "nope" in <% nope:x %>: use one of action, k3s`},
		"an unknown name as the input":        {"<% k3s:$nope %>", all, "unknown placeholder <% nope %>"},
		"a name without its $":                {"<% k3s:k8sMin %>", all, "k8sMin is a name: write $k8sMin for its value"},
		"no input":                            {"<% k3s: %>", all, "k3s needs an input, in <% k3s: %>"},
		"an action that is not one":           {"<% action:checkout@v7 %>", all, "an action is owner/repo[/path]@version, not checkout@v7"},
		"an action with no version":           {"<% action:actions/checkout %>", all, "an action is owner/repo[/path]@version"},
		"a literal that is not a minor":       {"<% k3s:v1 %>", all, "v1 is not a Kubernetes minor such as 1.34"},
		"a resolver name that is not one":     {"<% k-3s:1.34 %>", all, "is not a resolver name"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := ValidateWith(tt.text, names, tt.resolvers)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
	err := Validate("<% k3s:1.34 %>", names)
	require.Error(t, err, "a place that allows no resolver")
	assert.Contains(t, err.Error(), "this text has no resolvers")
}

func TestK3sIsNoLongerAModifier(t *testing.T) {
	_, err := Placeholders("<% k8sMin|k3s %>")

	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown modifier "k3s"`)
}

func TestAResolverCannotBeReadBack(t *testing.T) {
	err := CheckReversible("<% k3s:1.34 %>")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "resolver k3s of <% k3s:1.34 %> cannot be read back")
}

func TestRenderWithWritesValuesBareAndReturnsTheirNotes(t *testing.T) {
	resolvers := Resolvers{ResolverAction: func(_ context.Context, c Call) (Value, error) {
		return Value{Text: "actions/checkout@abc", Note: "v7.0.1"}, nil
	}}
	text := "a: '<% core %>'\nb: <% line %>\nc: <% action:actions/checkout@v7 %> <% core|upper %>\n"

	got, notes, err := RenderWith(resolverCtx, text, map[string]string{"core": "c0ffee", "line": "v2.16"}, map[string]string{"core": "tracking automation-core"}, resolvers)

	require.NoError(t, err)
	assert.Equal(t, "a: 'c0ffee'\nb: v2.16\nc: actions/checkout@abc C0FFEE\n", got, "the value bare, modifiers respelling it alone")
	assert.Equal(t, []Note{
		{Line: 1, Value: "c0ffee", Text: "tracking automation-core"},
		{Line: 3, Value: "actions/checkout@abc", Text: "v7.0.1"},
		{Line: 3, Value: "C0FFEE", Text: "tracking automation-core"},
	}, notes)
}
