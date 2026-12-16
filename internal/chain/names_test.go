package chain_test

import (
	"testing"

	"github.com/rancher/orbs-automation/internal/apis/v1alpha3"
	"github.com/rancher/orbs-automation/internal/calver"
	"github.com/rancher/orbs-automation/internal/chain"
	"github.com/rancher/orbs-automation/internal/tagscheme"
	"github.com/stretchr/testify/assert"
)

func TestTheNamesTheDomainUsesAreTheOnesTheConfigAccepts(t *testing.T) {
	for config, domain := range map[string]string{
		v1alpha3.LayoutSingle:            chain.LayoutSingle,
		v1alpha3.LayoutPerLine:           chain.LayoutPerLine,
		v1alpha3.HoldsRelease:            chain.HoldsRelease,
		v1alpha3.HoldsSeries:             chain.HoldsSeries,
		v1alpha3.HoldsBranch:             chain.HoldsBranch,
		v1alpha3.HoldsOwnVersion:         chain.HoldsOwnVersion,
		v1alpha3.AcceptAll:               chain.AcceptAll,
		v1alpha3.PatternFollowUpstream:   chain.PatternFollowUpstream,
		v1alpha3.PatternUpstreamPatch:    chain.PatternUpstreamPatch,
		v1alpha3.RegistryDockerHub:       chain.RegistryDockerHub,
		v1alpha3.RegistryPrimeStaging:    chain.RegistryPrimeStaging,
		v1alpha3.RegistryPrimeProduction: chain.RegistryPrimeProduction,
		v1alpha3.SchemeSemver:            tagscheme.Semver,
		v1alpha3.SchemeCalverLineStage:   tagscheme.CalverLineStage,
		v1alpha3.StageDev:                calver.StageDev,
		v1alpha3.StageStable:             calver.StageStable,
	} {
		assert.Equal(t, config, domain)
	}
}

// chartVersion is accepted in config and has no scheme in the domain yet, so the
// stream of one is not read: tagscheme.ForStream says so.
func TestASchemeTheConfigAcceptsHasADomainOwnerOrIsNotBuilt(t *testing.T) {
	owned := map[string]bool{tagscheme.Semver: true, tagscheme.CalverLineStage: true}
	unbuilt := map[string]bool{v1alpha3.SchemeChartVersion: true}
	for _, name := range []string{v1alpha3.SchemeSemver, v1alpha3.SchemeCalverLineStage, v1alpha3.SchemeChartVersion} {
		assert.True(t, owned[name] != unbuilt[name], name)
	}
}
