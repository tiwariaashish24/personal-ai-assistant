package engine

import (
	"regexp"
	"strings"
)

var (
	memoryExtendedSecretPattern = regexp.MustCompile(`(?i)(?:` +
		`(password|passwd|pwd|passcode|pin\s*code|otp|one[- ]time[- ]pass|cvv|cvc)\s*[:=]\s*\S+|` +
		`(api[_ -]?key|access[_ -]?token|refresh[_ -]?token|auth[_ -]?token|id[_ -]?token|session[_ -]?token|bearer|token|client[_ -]?secret|private[_ -]?key|secret[_ -]?key|secret)\s*[:=]\s*\S+|` +
		`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|` +
		`\bAKIA[0-9A-Z]{16}\b|` +
		`\bAIza[0-9A-Za-z_\-]{30,}\b|` +
		`\bsk-[0-9A-Za-z_\-]{20,}\b|` +
		`\bgh[pousr]_[0-9A-Za-z]{20,}\b|` +
		`\beyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{6,}\b` +
		`)`)

	memoryEmailPattern       = regexp.MustCompile(`(?i)\b[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}\b`)
	memoryPhonePattern       = regexp.MustCompile(`(?:\+?\d[\d\s\-()]{7,}\d)`)
	memoryCardPattern        = regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`)
	memoryAddressPattern     = regexp.MustCompile(`(?i)\b(\d{1,5}\s+[a-z0-9.\s]{2,30}\b(street|st|avenue|ave|road|rd|boulevard|blvd|lane|ln|drive|dr|apartment|apt|suite|sector)\b|home address|mailing address|street address)\b`)
	memoryGovIDPattern       = regexp.MustCompile(`(?i)\b(ssn|social security|passport(\s+number)?|aadhaar|aadhar|pan\s+card|pan\s+number|driver'?s?\s+license|tax\s+id|national\s+id)\b`)
	memoryHealthPattern      = regexp.MustCompile(`(?i)\b(diagnos(ed|is)|medication|prescription|allergic|allergy|asthma|diabetes|depression|anxiety|blood\s+(type|pressure)|surgery|medical\s+condition|health\s+issue|cancer|insulin|disease|therapy|hospital)\b`)
	memoryFinancialPattern   = regexp.MustCompile(`(?i)\b(salary|income|net\s+worth|bank\s+account|account\s+number|routing\s+number|ifsc|iban|credit\s+card|debit\s+card|mortgage|debt|loan\s+balance|tax\s+return|paycheck|wage)\b`)
	memoryPersonalPIIPattern = regexp.MustCompile(`(?i)\b(date\s+of\s+birth|dob|born\s+on|birthday\s+is|my\s+religion|political\s+view|political\s+party|sexual\s+orientation|marital\s+status|biometric)\b`)
	memorySensitiveCategory  = map[string]string{
		"health":    "health information",
		"medical":   "medical information",
		"financial": "financial information",
		"finance":   "financial information",
		"identity":  "identity information",
		"pii":       "personal identifying information",
		"private":   "private personal information",
		"contact":   "contact details",
		"credential": "credential",
		"secret":    "secret",
	}

	memoryNegationTokens = map[string]bool{
		"not": true, "no": true, "never": true, "stop": true, "stopped": true,
		"quit": true, "avoid": true, "dislike": true, "hate": true, "dropped": true,
		"left": true, "retired": true, "replaced": true, "former": true, "deprecated": true,
	}

	memoryPreferencePairs = [][2]string{
		{"dark", "light"},
		{"prefer", "dislike"},
		{"like", "dislike"},
		{"use", "avoid"},
		{"love", "hate"},
		{"enable", "disable"},
		{"always", "never"},
		{"remote", "onsite"},
		{"tabs", "spaces"},
		{"windows", "linux"},
		{"windows", "macos"},
	}

	memoryNonLearningCommandPattern = regexp.MustCompile(`(?i)^(open|close|launch|play|pause|resume|stop|skip|next|previous|volume|mute|unmute|set\s+volume|set\s+brightness|brightness|screenshot|lock|sleep|shutdown|restart|cancel|search\s+(google|youtube|spotify)|whatsapp\s+(open|search|read|send)|outlook\s+(open|read|send)|media\s+|list\s+files|read\s+|delete\s+|mkdir|create\s+file|help|status|system|permissions|tasks|notifications|time)\b`)

	memoryPersonalSignalPattern = regexp.MustCompile(`(?i)\b(i\s+am|i'm|i\s+work|i\s+live|i\s+prefer|i\s+like|i\s+love|i\s+dislike|i\s+hate|i\s+use|i\s+switched|i\s+decided|i\s+plan|i\s+want\s+to|i'm\s+building|i\s+am\s+building|i'm\s+learning|i\s+am\s+learning|i'm\s+studying|i\s+am\s+studying|my\s+name|my\s+project|my\s+skill|my\s+goal|my\s+favorite|my\s+preferred|my\s+role|my\s+job|my\s+company|my\s+team|my\s+stack|we\s+decided|our\s+project|our\s+stack|call\s+me|mera\s+naam|main\s+.+\s+(?:seekh|kaam|bna)\s+raha)\b`)

	memoryStopWords = map[string]bool{
		"a": true, "an": true, "the": true, "is": true, "are": true, "was": true, "were": true,
		"to": true, "of": true, "in": true, "on": true, "at": true, "for": true, "with": true,
		"and": true, "or": true, "but": true, "my": true, "i": true, "me": true, "am": true,
		"user": true, "about": true, "that": true, "this": true, "it": true,
	}
)

// isCredentialMemory returns true if text contains passwords, API keys, tokens,
// private keys, or authentication secrets that must NEVER be saved anywhere.
func isCredentialMemory(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	return memorySecretPattern.MatchString(text) || memoryExtendedSecretPattern.MatchString(text)
}

// detectSensitiveMemory identifies PII/sensitive facts that require explicit
// user approval before entering the active memory graph.
func detectSensitiveMemory(text, category string) (bool, string) {
	cat := strings.ToLower(strings.TrimSpace(category))
	if reason, ok := memorySensitiveCategory[cat]; ok {
		return true, reason
	}
	switch {
	case memoryCardPattern.MatchString(text):
		return true, "payment card number"
	case memoryFinancialPattern.MatchString(text):
		return true, "financial information"
	case memoryHealthPattern.MatchString(text):
		return true, "health or medical information"
	case memoryGovIDPattern.MatchString(text):
		return true, "government ID information"
	case memoryEmailPattern.MatchString(text):
		return true, "email address"
	case memoryPhonePattern.MatchString(text):
		return true, "phone number"
	case memoryAddressPattern.MatchString(text):
		return true, "physical address"
	case memoryPersonalPIIPattern.MatchString(text):
		return true, "personal identifying information"
	default:
		return false, ""
	}
}

// shouldLearnFromConversation conservatively avoids calling the AI memory
// extractor on trivial commands, short chatter, or explicit opt-out phrases.
func shouldLearnFromConversation(text string) bool {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) < 12 || len(trimmed) > 6000 {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "don't remember") ||
		strings.Contains(lower, "do not remember") ||
		strings.Contains(lower, "forget that") ||
		strings.Contains(lower, "off the record") {
		return false
	}
	if isCredentialMemory(trimmed) {
		return false
	}
	if memoryNonLearningCommandPattern.MatchString(trimmed) && !memoryPersonalSignalPattern.MatchString(trimmed) {
		return false
	}
	return memoryPersonalSignalPattern.MatchString(trimmed)
}

func normalizeMemoryComparison(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevSpace = false
		} else if !prevSpace {
			b.WriteByte(' ')
			prevSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func memoryContentTokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, tok := range strings.Fields(normalizeMemoryComparison(s)) {
		if len(tok) >= 2 && !memoryStopWords[tok] {
			out[tok] = true
		}
	}
	return out
}

func memoryJaccard(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// memoryConflictReason returns ("", false) when two statements agree/duplicate,
// or a clear explanation when they conflict or represent a substantive update.
func memoryConflictReason(existing, proposed string) (string, bool) {
	ne := normalizeMemoryComparison(existing)
	np := normalizeMemoryComparison(proposed)
	if ne == "" || np == "" || ne == np {
		return "", false
	}
	te := memoryContentTokens(existing)
	tp := memoryContentTokens(proposed)

	// Polarity contradiction (negation flipped)
	eNeg, pNeg := false, false
	for t := range te {
		if memoryNegationTokens[t] {
			eNeg = true
			break
		}
	}
	for t := range tp {
		if memoryNegationTokens[t] {
			pNeg = true
			break
		}
	}
	if eNeg != pNeg && (memoryJaccard(te, tp) >= 0.25 || strings.Contains(np, "no longer") || strings.Contains(np, "switched")) {
		return "New memory reverses or negates the existing fact.", true
	}

	// Known opposing pairs (e.g. dark vs light mode, prefer vs dislike)
	for _, pair := range memoryPreferencePairs {
		if (te[pair[0]] && tp[pair[1]]) || (te[pair[1]] && tp[pair[0]]) {
			return "New memory conflicts with existing value (" + pair[0] + " vs " + pair[1] + ").", true
		}
	}

	// Substantive difference in description for same entity/name
	if memoryJaccard(te, tp) < 0.72 {
		return "New memory differs substantially from the existing stored description.", true
	}
	return "", false
}
