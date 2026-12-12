package config

// Unexported code reached by the external tests.
var (
	StripComments       = stripComments
	ListenOverlap       = listenOverlap
	ParseProviders      = parseProviders
	StarterProvidersRaw = starterProviders
)

// Constants shared by the internal and the external tests.
const (
	OriginCodeText = originCodeText
	ZaiName        = zaiName
)
