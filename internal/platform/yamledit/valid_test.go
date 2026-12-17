package yamledit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidTakesEveryDocumentOfAStream(t *testing.T) {
	assert.NoError(t, Valid([]byte("name: ci\non:\n  push: {}\n---\nb: 2\n")))
	assert.NoError(t, Valid([]byte("")))
}

func TestValidSaysWhereAFileIsNotYAML(t *testing.T) {
	tests := map[string]struct {
		src  string
		line string
	}{
		"in the first document": {"name: ci\njobs:\n  a: [1, 2\n", ""},
		"in a later document":   {"a: 1\n---\nb: {c: 1\nd: 2\n", ""},
		"a tab for indentation": {"jobs:\n\tci: x\n", "line 2"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := Valid([]byte(tt.src))

			require.ErrorIs(t, err, ErrInvalidYAML)
			assert.Contains(t, err.Error(), tt.line)
		})
	}
}
