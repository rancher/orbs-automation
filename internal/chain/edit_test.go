package chain_test

import (
	"testing"

	"github.com/rancher/orbs-automation/internal/chain/chaintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnEditKnowsItsEnv(t *testing.T) {
	g := chaintest.Load(t, pair(
		holding("holds-img", "{project: hold, artifact: img}", holdsImage),
		chaintest.Doc("Edit", "regen", "{holding: holds-img}", "  env:\n    GOTOOLCHAIN: \"<% goToolchain %>\"\n  postEdit:\n    - {run: [go, generate]}\n"),
		chaintest.Doc("Edit", "plain", "{holding: holds-img}", "  postEdit:\n    - {run: x}\n"),
	)...)

	edits := g.Holdings()[0].Edits()
	assert.Equal(t, map[string]string{"GOTOOLCHAIN": "<% goToolchain %>"}, edits[0].Env())
	assert.Empty(t, edits[1].Env())
}

func TestAStepIsNamedByItsCommandOrItsStrategy(t *testing.T) {
	g := chaintest.Load(t, pair(
		holding("holds-img", "{project: hold, artifact: img}", holdsImage),
		chaintest.Doc("Edit", "bump", "{holding: holds-img}", "  preEdit:\n    - {strategy: {name: removeIt, with: {a: b}}}\n    - {run: [make, prepare]}\n"),
	)...)

	pre := g.Holdings()[0].Edits()[0].PreEdit()

	require.Len(t, pre, 2)
	assert.True(t, pre[0].IsStrategy())
	assert.Equal(t, map[string][]string{"a": {"b"}}, pre[0].With)
	assert.Equal(t, "strategy removeIt", pre[0].String())
	assert.Equal(t, "make prepare", pre[1].String())
}
