package engine

import "testing"

func TestPhase2ScreenGuidanceIntentsAndNonHijack(t *testing.T) {
	positives := []string{
		"LISA, can you see my screen?",
		"Meri desktop screen dekho.",
		"Meri screen par kya dikh raha hai?",
		"Which application is currently open?",
		"Read this error.",
		"Explain the code on my screen.",
		"What changed on my screen?",
		"Tell me where the settings button is.",
		"Read the currently visible webpage.",
	}
	for _, q := range positives {
		if _, _, matched := screenGuidanceQuestion(q, false); !matched {
			t.Errorf("expected screen guidance match for %q", q)
		}
	}

	negatives := []string{
		"What is my name?",
		"Do you remember my skills?",
		"Where did we leave off on my project?",
		"Set a timer for ten minutes",
		"Find my resume PDF",
	}
	for _, q := range negatives {
		if _, _, matched := screenGuidanceQuestion(q, false); matched {
			t.Errorf("unrelated query %q must NOT route into screen guidance", q)
		}
	}
}
