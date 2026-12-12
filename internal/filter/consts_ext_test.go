package filter_test

// Literals repeated across the tests of this package.
const (
	mailIvan         = "ivan@example.com"
	mailXY           = "x@y.com"
	mailBodyIvan     = "mail ivan@example.com"
	keyText          = "text"
	keyData          = "data"
	keyDelta         = "delta"
	evTextDelta      = "text_delta"
	tokenMasked      = "[TOKEN_1]"
	pwMasked         = `{"password":"[TOKEN_1]"}`
	partAIL          = "AIL"
	textBracket      = "x ["
	evOutputTextDone = "response.output_text.done"
	fmtGotQ          = "got %q"
	fmtGotS          = "got %s"
	fmtGotNL         = "got:\n%s"
	fmtGotWantS      = "got  %s\nwant %s"
	fmtGotWantNL     = "got:\n%s\nwant:\n%s"
)
