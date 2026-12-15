package yamledit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// releaseYAML is a release.yaml of charts: a list of versions for each chart.
const releaseYAML = `fleet:
  - 110.0.5+up0.16.5
  - 110.0.5+up0.16.5-rc.1
rancher-backup:
  - 110.0.5+up11.0.6-rc.1
  - 110.0.4+up11.0.5
rancher-backup-crd:
  - 110.0.5+up11.0.6-rc.1
`

func TestListRemoveTakesOutTheLineOfTheItemOnly(t *testing.T) {
	out, removed, err := ListRemove([]byte(releaseYAML), "rancher-backup", "110.0.5+up11.0.6-rc.1")

	require.NoError(t, err)
	assert.True(t, removed)
	assert.Equal(t, `fleet:
  - 110.0.5+up0.16.5
  - 110.0.5+up0.16.5-rc.1
rancher-backup:
  - 110.0.4+up11.0.5
rancher-backup-crd:
  - 110.0.5+up11.0.6-rc.1
`, string(out))
}

func TestListRemoveOfTheLastItemLeavesAnEmptyList(t *testing.T) {
	out, removed, err := ListRemove([]byte(releaseYAML), "rancher-backup-crd", "110.0.5+up11.0.6-rc.1")

	require.NoError(t, err)
	assert.True(t, removed)
	assert.Equal(t, `fleet:
  - 110.0.5+up0.16.5
  - 110.0.5+up0.16.5-rc.1
rancher-backup:
  - 110.0.5+up11.0.6-rc.1
  - 110.0.4+up11.0.5
rancher-backup-crd: []
`, string(out))
}

func TestListRemoveOfWhatIsNotThereChangesNothing(t *testing.T) {
	for name, tt := range map[string]struct{ key, value string }{
		"a value not in the list": {"rancher-backup", "1.0.0"},
		"a key not in the file":   {"rancher-monitoring", "1.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			out, removed, err := ListRemove([]byte(releaseYAML), tt.key, tt.value)

			require.NoError(t, err)
			assert.False(t, removed)
			assert.Equal(t, releaseYAML, string(out))
		})
	}
}

func TestListPrependPutsTheValueFirst(t *testing.T) {
	out, err := ListPrepend([]byte(releaseYAML), "rancher-backup", "110.0.5+up11.0.6")

	require.NoError(t, err)
	assert.Equal(t, `fleet:
  - 110.0.5+up0.16.5
  - 110.0.5+up0.16.5-rc.1
rancher-backup:
  - 110.0.5+up11.0.6
  - 110.0.5+up11.0.6-rc.1
  - 110.0.4+up11.0.5
rancher-backup-crd:
  - 110.0.5+up11.0.6-rc.1
`, string(out))
}

func TestListPrependAddsAKeyThatIsNotThere(t *testing.T) {
	out, err := ListPrepend([]byte("fleet:\n  - 1.0.0\n"), "rancher-backup", "110.0.5+up11.0.6")

	require.NoError(t, err)
	assert.Equal(t, "fleet:\n  - 1.0.0\nrancher-backup:\n  - 110.0.5+up11.0.6\n", string(out))
}

func TestListPrependFillsAnEmptyList(t *testing.T) {
	out, err := ListPrepend([]byte("rancher-backup: []\nfleet:\n  - 1.0.0\n"), "rancher-backup", "110.0.5+up11.0.6")

	require.NoError(t, err)
	assert.Equal(t, "rancher-backup:\n  - 110.0.5+up11.0.6\nfleet:\n  - 1.0.0\n", string(out))
}

func TestListPrependOfAValueAlreadyThereChangesNothing(t *testing.T) {
	out, err := ListPrepend([]byte(releaseYAML), "rancher-backup", "110.0.4+up11.0.5")

	require.NoError(t, err)
	assert.Equal(t, releaseYAML, string(out))
}

func TestTheListEditsRefuseWhatIsNotAListOfTheirShape(t *testing.T) {
	src := []byte("name: x\nflow: [a, b]\n")

	_, _, err := ListRemove(src, "name", "x")
	require.ErrorIs(t, err, ErrUnsupported, "a scalar is not a list")
	_, err = ListPrepend(src, "flow", "c")
	require.ErrorIs(t, err, ErrUnsupported, "a flow list with items is left alone")
}
