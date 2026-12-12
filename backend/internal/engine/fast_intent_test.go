package engine

import (
	"errors"
	"strings"
	"testing"
)

func TestFastLocalCommandPatterns(t *testing.T) {
	assistant, _ := newTestEngine(t)
	assistant.launch = func(string, ...string) error { return nil }

	cases := []struct {
		input       string
		expectedSub string
		shouldMatch bool
	}{
		{
			input:       "open youtube in chrome and play song",
			expectedSub: "chrome",
			shouldMatch: true,
		},
		{
			input:       "open brave and navigate youtube and play Travis Scott's song",
			expectedSub: "brave",
			shouldMatch: true,
		},
		{
			input:       "open brave and navigate youtube",
			expectedSub: "brave",
			shouldMatch: true,
		},
		{
			input:       "open youtube and play song",
			expectedSub: "YouTube",
			shouldMatch: true,
		},
		{
			input:       "send message on whatsapp some one",
			expectedSub: "WhatsApp",
			shouldMatch: true,
		},
		{
			input:       "what time is it",
			expectedSub: "The current time is",
			shouldMatch: true,
		},
		{
			input:       "who is Albert Einstein",
			expectedSub: "",
			shouldMatch: false, // Should NOT match fast intent; should go to AI
		},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			res, handled, err := assistant.tryFastLocalCommand(tc.input)
			if handled != tc.shouldMatch {
				t.Fatalf("input %q: handled = %v, want %v (err = %v, output = %q)", tc.input, handled, tc.shouldMatch, err, res.Output)
			}
			combined := res.Output + " " + res.Confirmation
			var confirmation *confirmationRequiredError
			if errors.As(err, &confirmation) {
				combined += " " + confirmation.prompt
			} else if err != nil {
				t.Fatalf("input %q returned unexpected error: %v", tc.input, err)
			}
			if tc.shouldMatch && !strings.Contains(combined, tc.expectedSub) {
				t.Errorf("input %q: output/confirmation %q does not contain %q", tc.input, combined, tc.expectedSub)
			}
		})
	}
}
