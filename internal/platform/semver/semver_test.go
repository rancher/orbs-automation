package semver

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		input  string
		semver bool
		pre    bool
		build  bool
	}{
		{"1.2.3", true, false, false},
		{"v1.2.3", true, false, false},
		{"0.0.0", true, false, false},
		{"1.2.3-rc.1", true, true, false},
		{"v1.2.3-beta", true, true, false},
		{"1.2.3+build.1", true, false, true},
		{"1.2.3-rc.1+build.1", true, true, true},
		{"1.2.3+build-5", true, false, true},
		{"1.2.3-hotfix-1", true, true, false},
		{"1.2.3-01", false, true, false},
		{"1.2.3-rc.01", false, true, false},
		{"99999999999999999999.0.0", false, false, false},
		{"1.2.3-", false, true, false},
		{"01.2.3-rc", false, true, false},
		{"1.2.3-rc..1", false, true, false},
		{"1.2.3+", false, false, true},
		{"1.2.3+a+b", false, false, true},
		{"hotfix+urgent", false, false, true},
		{"1.2-rc.1", false, false, false},
		{"1.2.3.4-rc", false, false, false},
		{"1.2.3_rc", false, false, false},
		{"V1.2.3-rc", false, false, false},
		{"vv1.2.3", false, false, false},
		{"vv1.2.3-rc", false, false, false},
		{"qa-build-42", false, false, false},
		{"", false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := Classify(tt.input)

			assert.Equal(t, tt.input, got.Input)
			assert.Equal(t, tt.semver, got.IsSemver, "IsSemver")
			assert.Equal(t, tt.pre, got.HasPrerelease, "HasPrerelease")
			assert.Equal(t, tt.build, got.HasBuildMeta, "HasBuildMeta")
		})
	}
}

func TestClassifyStripsOneLeadingV(t *testing.T) {
	for input, want := range map[string]string{
		"v1.2.3":  "1.2.3",
		"vv1.2.3": "v1.2.3",
		"V1.2.3":  "V1.2.3",
		"1.2.3":   "1.2.3",
		"":        "",
	} {
		assert.Equal(t, want, Classify(input).Version, "Classify(%q).Version", input)
	}
}
