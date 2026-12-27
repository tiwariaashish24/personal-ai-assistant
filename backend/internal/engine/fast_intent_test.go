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

func TestDesktopMouseScrollAndFormRegexesAndStop(t *testing.T) {
	assistant, _ := newTestEngine(t)

	// Continuous scroll stop must always match even without a live Windows client.
	res, handled, err := assistant.tryFastLocalCommand("stop scrolling")
	if !handled || err != nil || !strings.Contains(res.Output, "scroll") {
		t.Fatalf("stop scrolling: handled=%v err=%v output=%q", handled, err, res.Output)
	}
	res, handled, err = assistant.tryFastLocalCommand("scroll band karo")
	if !handled || err != nil || !strings.Contains(res.Output, "scroll") {
		t.Fatalf("scroll band karo: handled=%v err=%v output=%q", handled, err, res.Output)
	}

	// Verify regex parsing for English, Hindi, and Hinglish desktop control patterns.
	if m := reClickTarget.FindStringSubmatch("double click Portfolio folder"); len(m) != 3 || !strings.Contains(strings.ToLower(m[1]), "double") || m[2] != "Portfolio folder" {
		t.Fatalf("double click parse failed: %v", m)
	}
	if m := reClickTarget.FindStringSubmatch("right-click Submit"); len(m) != 3 || !strings.Contains(strings.ToLower(m[1]), "right") || m[2] != "Submit" {
		t.Fatalf("right-click parse failed: %v", m)
	}
	if m := reClickTarget.FindStringSubmatch("middle click Link"); len(m) != 3 || !strings.Contains(strings.ToLower(m[1]), "middle") || m[2] != "Link" {
		t.Fatalf("middle click parse failed: %v", m)
	}
	if m := reHinglishClickTarget.FindStringSubmatch("is button par click karo"); len(m) != 3 || m[1] != "button" {
		t.Fatalf("Hinglish click parse failed: %v", m)
	}
	if m := reClickAtCoords.FindStringSubmatch("right click at 250, 400"); len(m) != 4 || m[2] != "250" || m[3] != "400" {
		t.Fatalf("coordinate click parse failed: %v", m)
	}
	if m := reMoveMouseCoords.FindStringSubmatch("move mouse to -100, 200"); len(m) != 3 || m[1] != "-100" || m[2] != "200" {
		t.Fatalf("move mouse parse failed (negative multi-monitor coord): %v", m)
	}
	if m := reDragCoords.FindStringSubmatch("drag from 10, 20 to 300, 400"); len(m) != 5 || m[1] != "10" || m[4] != "400" {
		t.Fatalf("drag parse failed: %v", m)
	}
	for _, sample := range []string{"scroll left", "scroll right", "scroll to top", "scroll to bottom", "scroll down slowly 8", "keep scrolling down fast"} {
		if m := reScrollCommand.FindStringSubmatch(sample); len(m) < 3 {
			t.Fatalf("scroll regex failed to match %q", sample)
		}
	}
	for _, sample := range []string{"neeche scroll karo", "upar scroll karo", "daaye scroll karo", "baaye scroll karo", "sabse upar jao", "sabse neeche jao"} {
		if m := reHinglishScroll.FindStringSubmatch(sample); len(m) != 2 {
			t.Fatalf("Hinglish scroll regex failed to match %q", sample)
		}
	}
	if m := reFillField.FindStringSubmatch("fill email with user@example.com"); len(m) != 3 || m[1] != "email" || m[2] != "user@example.com" {
		t.Fatalf("fill field parse failed: %v", m)
	}
	if m := reTypeIntoField.FindStringSubmatch("type lofi beats into search bar"); len(m) != 3 || m[1] != "lofi beats" || m[2] != "search bar" {
		t.Fatalf("type into field parse failed: %v", m)
	}
	if m := reHinglishFillField.FindStringSubmatch("search bar me lofi likho"); len(m) != 3 || m[1] != "search bar" || m[2] != "lofi" {
		t.Fatalf("Hinglish fill field parse failed: %v", m)
	}
}

func TestToolSelectionIncludesDesktopControlCapabilities(t *testing.T) {
	for _, prompt := range []string{
		"scroll right",
		"double-click the folder",
		"right-click here",
		"drag from 10,20 to 100,200",
		"fill the search bar",
		"is button par click karo",
		"neeche scroll karo",
	} {
		tools := selectAIToolsForInput(prompt)
		found := false
		for _, tool := range tools {
			if tool.Function.Name == "ui_automate" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected ui_automate to be selected for %q", prompt)
		}
	}
}
