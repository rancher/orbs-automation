package templates

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTagsRender(t *testing.T) {
	vars := map[string]string{"source": "SCC Operator", "version": "v0.5.3", "line": "v2.16", "empty": ""}
	tests := []struct {
		name, text, want string
	}{
		{"no placeholder", "plain text", "plain text"},
		{"one placeholder, spaced", "Update <% source %>", "Update SCC Operator"},
		{"one placeholder, compact", "Update <%source%>", "Update SCC Operator"},
		{"spaces on one side only", "<% source%>-<%version %>", "SCC Operator-v0.5.3"},
		{"adjacent placeholders", "<% source %><% version %>", "SCC Operatorv0.5.3"},
		{"an empty value", "a<% empty %>b", "ab"},
		{"modifiers", "<% line|trimprefix:v %>", "2.16"},
		{"an escaped open delimiter", "<%% source %>", "<% source %>"},
		{"a close delimiter outside a placeholder is text", "50%> done", "50%> done"},
		{"braces are text", "{source} {{ x }}", "{source} {{ x }}"},
		{"a GitHub expression is text", "tag: ${{ github.ref_name }}", "tag: ${{ github.ref_name }}"},
		{"a YAML flow map is text", "with: {ref: <% version %>}", "with: {ref: v0.5.3}"},
		{"bash tests and parameter expansion are text", `[[ -n "${x%.*}" ]] && echo <% source %>`, `[[ -n "${x%.*}" ]] && echo SCC Operator`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Tags.Render(tt.text, vars)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTagsRenderErrors(t *testing.T) {
	vars := map[string]string{"a": "1"}
	tests := []struct {
		name, text, want string
	}{
		{"an unknown placeholder", "<% nope %>", "unknown placeholder <% nope %>"},
		{"an unclosed placeholder", "<% a", "unclosed <%"},
		{"an empty placeholder", "<% %>", "empty placeholder"},
		{"a placeholder that is not a name", "<% a b %>", "<% a b %> is not a placeholder name"},
		{"an unknown modifier", "<% a|reverse %>", `unknown modifier "reverse" in <% a|reverse %>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Tags.Render(tt.text, vars)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestTagsPlaceholdersAndValidate(t *testing.T) {
	got, err := Tags.Placeholders("[<% branch %>] <% source %> to <%version%> for <% source %>, <%% literal %>")
	require.NoError(t, err)
	assert.Equal(t, []string{"branch", "source", "version"}, got)

	require.NoError(t, Tags.Validate("<% line|trimprefix:v %>", []string{"line"}))
	err = Tags.Validate("<% sourc %>", []string{"source"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "<% sourc %>")
}

func TestFromBraces(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"no placeholder", "dan/", "dan/"},
		{"one placeholder", "bot/{consumer}-", "bot/<% consumer %>-"},
		{"modifiers are kept", "{branch|trimprefix:release/}/", "<% branch|trimprefix:release/ %>/"},
		{"escaped braces become braces", "{{x}}-{line}", "{x}-<% line %>"},
		{"a literal <% is escaped", "<%{line}", "<%%<% line %>"},
		{"an empty text", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FromBraces(tt.text)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)

			_, err = Tags.Placeholders(got)
			assert.NoError(t, err, "the rewrite parses as Tags")
		})
	}
}

func TestFromBracesRefusesAMalformedText(t *testing.T) {
	_, err := FromBraces("bot/{consumer")
	assert.Error(t, err)
}

func TestTagsCheckReversible(t *testing.T) {
	assert.NoError(t, Tags.CheckReversible("<% image %>:<% tag|trimprefix:v %>"))
	err := Tags.CheckReversible("<% tag|upper %>")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "<% tag %>")
}
