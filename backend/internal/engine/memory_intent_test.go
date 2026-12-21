package engine

import (
	"context"
	"strings"
	"testing"
)

func TestMemoryIntentRememberProfileAndCredentialRejection(t *testing.T) {
	store, err := OpenAgentTaskStore("file:memory-intent-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &Engine{memoryGraph: NewMemoryGraphStore(store.db)}
	res, handled, err := e.executeMemoryIntent(context.Background(), "Remember that I am building LISA")
	if err != nil || !handled || !strings.Contains(res.Output, "Remembered") {
		t.Fatalf("remember: %+v %v %v", res, handled, err)
	}
	res, handled, err = e.executeMemoryIntent(context.Background(), "What do you know about me?")
	if err != nil || !handled || !strings.Contains(res.Output, "LISA") {
		t.Fatalf("recall: %+v %v %v", res, handled, err)
	}
	_, handled, err = e.executeMemoryIntent(context.Background(), "Remember this: API key: abc123")
	if err == nil || !handled {
		t.Fatalf("credential was not rejected: handled=%v err=%v", handled, err)
	}
}
