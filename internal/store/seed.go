package store

// SeedPolicyText is the baseline CSP policy (policy-v1) shipped with the
// sample fixture. Every sample report's original-policy matches this text so
// imported events are tagged with policy-v1 as their captured version.
const SeedPolicyText = "default-src 'self'; script-src 'self' https://cdn.example.net https://js.example.com; style-src 'self' https://cdn.example.net; img-src 'self' data: https://images.example.com; font-src 'self' https://fonts.example.net; connect-src 'self' https://api.example.com; frame-src 'none'; worker-src 'self'; base-uri 'self'; form-action 'self'"
