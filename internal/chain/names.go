package chain

// The names the graph presents to the domain, which the domain uses without
// importing the API version that spells them in config. names_test.go checks
// each is the one the config accepts.
const (
	LayoutSingle  = "single"
	LayoutPerLine = "perLine"

	HoldsRelease = "release"
	HoldsSeries  = "series"
	HoldsBranch  = "branch"
	// HoldsOwnVersion is a version of the holder's own, kept beside an artifact's
	// releases.
	HoldsOwnVersion = "ownVersion"
	AcceptAll       = "all"

	// The patterns of a landing: how a chart's team forms its minor and patch.
	PatternFollowUpstream = "followUpstream"
	PatternUpstreamPatch  = "upstreamPatch"

	RegistryDockerHub       = "dockerhub"
	RegistryPrimeStaging    = "prime-staging"
	RegistryPrimeProduction = "prime-production"
)
