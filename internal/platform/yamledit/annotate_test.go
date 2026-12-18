package yamledit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnnotatePlacesEachNoteByItsField(t *testing.T) {
	tests := map[string]struct {
		src   string
		notes []Note
		want  string
	}{
		"a plain field, at the end of its line": {
			"uses: x@abc\nb: 1\n",
			[]Note{{1, "x@abc", "v1.2.3"}},
			"uses: x@abc # v1.2.3\nb: 1\n",
		},
		"a quoted field, after the quote": {
			"ref: 'abc'\n",
			[]Note{{1, "abc", "tracking automation-core"}},
			"ref: 'abc' # tracking automation-core\n",
		},
		"two notes on a line, joined": {
			"a: x@abc y@def\n",
			[]Note{{1, "x@abc", "v1"}, {1, "y@def", "v2"}},
			"a: x@abc y@def # v1; v2\n",
		},
		"a line with no newline at the end": {
			"a: abc",
			[]Note{{1, "abc", "v1"}},
			"a: abc # v1",
		},
		"a literal block, above the line that opens it": {
			"steps:\n  - name: fetch\n    run: |\n      git fetch origin abc\n      echo done\n  - run: make\n",
			[]Note{{4, "abc", "tracking automation-core"}},
			"steps:\n  - name: fetch\n    # abc: tracking automation-core\n    run: |\n      git fetch origin abc\n      echo done\n  - run: make\n",
		},
		"a block that is a list item, above its dash": {
			"steps:\n  - run: |\n      git fetch origin abc\n",
			[]Note{{3, "abc", "tracking main"}},
			"steps:\n  # abc: tracking main\n  - run: |\n      git fetch origin abc\n",
		},
		"a folded block with a blank line, each note once in order": {
			"a: >-\n  first abc\n\n  then def and abc\nb: x@ghi\n",
			[]Note{{2, "abc", "tracking automation-core"}, {4, "def", "v2"}, {4, "abc", "tracking automation-core"}, {5, "x@ghi", "v3"}},
			"# abc: tracking automation-core\n# def: v2\na: >-\n  first abc\n\n  then def and abc\nb: x@ghi # v3\n",
		},
		"the line after a block is a plain field": {
			"job:\n  run: |\n    echo abc\n  ref: abc\n",
			[]Note{{3, "abc", "t"}, {4, "abc", "t"}},
			"job:\n  # abc: t\n  run: |\n    echo abc\n  ref: abc # t\n",
		},
		"a later document of a stream": {
			"a: 1\n---\nrun: |\n  echo abc\n",
			[]Note{{4, "abc", "t"}},
			"a: 1\n---\n# abc: t\nrun: |\n  echo abc\n",
		},
		"no notes, the file as it is": {"a: 1\n", nil, "a: 1\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := Annotate([]byte(tt.src), tt.notes)

			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
			require.NoError(t, Valid(got))
		})
	}
}
