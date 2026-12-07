package sanitizer

// Finding describes one sanitization action taken on an uploaded SVG.
type Finding struct {
	// Code is a stable machine-readable rule identifier.
	Code string `json:"code"`
	// Severity is "danger" or "info".
	Severity string `json:"severity"`
	// Element is the XML element local name where the issue was found.
	Element string `json:"element,omitempty"`
	// Target is the attribute name, CSS declaration, or removed node kind.
	Target string `json:"target,omitempty"`
	// Detail carries a short human-readable explanation.
	Detail string `json:"detail,omitempty"`
}

// Result is the agreed sanitizer output contract.
type Result struct {
	// OK is false when the input cannot be sanitized into a usable SVG.
	OK bool `json:"ok"`
	// Rejected is true when the document is structurally invalid rather
	// than merely containing removable dangerous content.
	Rejected bool `json:"rejected,omitempty"`
	// Reason explains a rejection; empty on success.
	Reason string `json:"reason,omitempty"`
	// Cleaned is the sanitized SVG markup. It is empty on rejection.
	Cleaned []byte `json:"-"`
	// Findings lists every structural/script/event/external issue handled.
	Findings []Finding `json:"findings"`
	// HasForeignObject reports whether a foreignObject subtree was processed.
	HasForeignObject bool `json:"hasForeignObject"`
}
