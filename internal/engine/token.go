package engine

// TokenKind identifies a lexed template construct.
type TokenKind int

const (
	TokenText TokenKind = iota
	TokenVar
	TokenIf
	TokenElseIf
	TokenElse
	TokenEndIf
	TokenEach
	TokenEndEach
)

// Token is a single lexical unit. Line and Col are 1-based positions of the
// tag opening ({{) so every diagnostic can point back into the source.
type Token struct {
	Kind TokenKind
	// Text holds the raw text for TokenText, otherwise the trimmed inner
	// expression for tags.
	Text string
	Line int
	Col  int
	// Start/End are byte offsets in the source; End points just past }}.
	Start int
	End   int
	// VarName is the loop variable for TokenEach.
	VarName string
}
