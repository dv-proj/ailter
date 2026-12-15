package proxy_test

// Literals repeated across the tests of this package.
const (
	hdrContentType = "Content-Type"
	hdrAilter      = "X-Ailter"
	mimeJSON       = "application/json"
	mimePlain      = "text/plain"
	pathMessages   = "/v1/messages"
	fmtUpstreamGot = "upstream got %q"
	fmtStatusBody  = "status %d body %s"
	fmtLogS        = "log: %s"
	fmtStatus      = "status %d"
	mailRaw        = "mail a@b.com"
	mailMasked     = "mail [EMAIL_1]"
	msgUpstreamHit = "upstream received a request"
	bodyCallPhone  = `{"messages":[{"content":"call +7 916 123-45-67"}]}`
	cfgTokenBlock  = `{"modules":{"token":"block"}}`
)
