// Built-in regional rules. This table intentionally mirrors
// internal/rules/rules.go so the offline engine and the Go API agree.
export const KNOWN_RULES = Object.freeze({
  US: { region: 'US', countryCode: '1', trunkPrefix: '', groups: [3, 3, 4], maxDigits: 10, known: true },
  CN: { region: 'CN', countryCode: '86', trunkPrefix: '0', groups: [3, 4, 4], maxDigits: 11, known: true },
  GB: { region: 'GB', countryCode: '44', trunkPrefix: '0', groups: [4, 3, 3], maxDigits: 10, known: true },
  DE: { region: 'DE', countryCode: '49', trunkPrefix: '0', groups: [3, 4, 4], maxDigits: 11, known: true },
  JP: { region: 'JP', countryCode: '81', trunkPrefix: '0', groups: [2, 4, 4], maxDigits: 10, known: true },
});

// E.164 caps national numbers at 15 digits; used by the fallback only.
const FALLBACK_MAX_DIGITS = 15;

export function knownRegions() {
  return Object.keys(KNOWN_RULES);
}

// Look up the curated rule for a region. Unknown regions get a
// conservative fallback: no invented country prefix, no separators, only
// the 15-digit safety bound. Returns { rule, known }.
export function lookupRule(region) {
  const curated = KNOWN_RULES[region];
  if (curated) {
    return { rule: { ...curated, groups: [...curated.groups] }, known: true };
  }
  return {
    rule: {
      region,
      countryCode: '',
      trunkPrefix: '',
      groups: null,
      maxDigits: FALLBACK_MAX_DIGITS,
      known: false,
    },
    known: false,
  };
}
