package templates

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ctxKey struct{}

// newestK3s is a k3s lookup over a fixed list, which records the values it is
// asked for and the context it is given.
func newestK3s(asked *[]string) Lookup {
	return func(ctx context.Context, minor string) (string, error) {
		*asked = append(*asked, minor)
		if ctx.Value(ctxKey{}) != "the caller's" {
			return "", errors.New("not the caller's context")
		}
		switch minor {
		case "1.35":
			return "v1.35.9+k3s1", nil
		case "1.37":
			return "v1.37.1+k3s1", nil
		}
		return "", errors.New("no k3s release of " + minor)
	}
}

func TestRenderWithResolvesALookup(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxKey{}, "the caller's")
	vars := map[string]string{"k8sMin": "1.35", "k8sMax": "1.37", "line": "v2.16"}
	tests := []struct {
		name, text, want string
		asked            []string
	}{
		{"one lookup", "<% k8sMin|k3s %>", "v1.35.9+k3s1", []string{"1.35"}},
		{"two lookups", `'["<% k8sMin|k3s %>", "<% k8sMax|k3s %>"]'`, `'["v1.35.9+k3s1", "v1.37.1+k3s1"]'`, []string{"1.35", "1.37"}},
		{"a modifier after a lookup respells what it resolved", "<% k8sMin|k3s|trimprefix:v %>", "1.35.9+k3s1", []string{"1.35"}},
		{"a modifier before a lookup respells what it is given", "<% line|trimprefix:v2.|replace:16=1.37|k3s %>", "v1.37.1+k3s1", []string{"1.37"}},
		{"a text with no lookup asks nothing", "<% line %>", "v2.16", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string

			got, err := RenderWith(ctx, tt.text, vars, Lookups{LookupK3s: newestK3s(&asked)})

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.asked, asked)
		})
	}
}

func TestRenderWithLookupErrors(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxKey{}, "the caller's")
	vars := map[string]string{"k8sMin": "1.30"}
	var asked []string

	_, err := RenderWith(ctx, "<% k8sMin|k3s %>", vars, Lookups{LookupK3s: newestK3s(&asked)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "k3s")
	assert.Contains(t, err.Error(), "no k3s release of 1.30", "the lookup's own error is kept")

	_, err = RenderWith(ctx, "<% k8sMin|k3s %>", vars, nil)
	require.Error(t, err, "a lookup with no function is an error")
	assert.Contains(t, err.Error(), "k3s")
}

func TestRenderRefusesALookup(t *testing.T) {
	_, err := Render("<% k8sMin|k3s %>", map[string]string{"k8sMin": "1.35"})

	require.Error(t, err, "a text filled with no lookups cannot use one")
	assert.Contains(t, err.Error(), "lookup k3s")
	assert.NotContains(t, err.Error(), "unknown modifier", "k3s is a known lookup")
}

func TestALookupTakesNoArgument(t *testing.T) {
	_, err := Placeholders("<% k8sMin|k3s:x %>")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "k3s takes no argument")
}

func TestValidateAllowsALookupOnlyWhereThePlaceDoes(t *testing.T) {
	names := []string{"k8sMin"}

	require.NoError(t, ValidateWith("<% k8sMin|k3s %>", names, []string{LookupK3s}))

	err := ValidateWith("<% k8sMin|k3s %>", names, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lookup k3s")

	err = Validate("<% k8sMin|k3s %>", names)
	require.Error(t, err, "a place that allows no lookup")
	assert.Contains(t, err.Error(), "lookup k3s")

	assert.Error(t, ValidateWith("<% other|k3s %>", names, []string{LookupK3s}), "the name is still checked")
	assert.Error(t, ValidateWith("<% k8sMin|nope %>", names, []string{LookupK3s}), "an unknown modifier is still an error")
}

func TestALookupIsNotReversible(t *testing.T) {
	err := CheckReversible("<% k8sMin|k3s %>")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "modifier k3s of <% k8sMin %> loses information")
}
