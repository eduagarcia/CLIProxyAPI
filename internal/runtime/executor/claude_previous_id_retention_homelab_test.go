package executor

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
)

// The continuity history keeps the previous message ID of every request for a
// long time. The ID must be a copy: a substring of the request keeps the whole
// body (about 1 MB each) in memory. Upstream issue #9478, fix proposed in #9479.
func TestHomelabPreviousMessageIDDoesNotRetainRequestBody(t *testing.T) {
	const requests, bodySize = 32, 1 << 20
	ids := make([]string, 0, requests)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 0; i < requests; i++ {
		want := fmt.Sprintf("msg_%08d", i)
		body := []byte(`{"messages":[{"role":"user","content":"` + strings.Repeat("x", bodySize) +
			`"}],"diagnostics":{"previous_message_id":"` + want + `"}}`)
		state := claudeDiagnosticsRequestState{key: "test"}
		syncClaudeSentPredecessorFromFinalDoc(&state, ojson.NewDoc(body))
		if state.sentPreviousMessageID != want {
			t.Fatalf("sentPreviousMessageID = %q, want %q", state.sentPreviousMessageID, want)
		}
		ids = append(ids, state.sentPreviousMessageID)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(ids)
	if grew := int64(after.HeapAlloc) - int64(before.HeapAlloc); grew > requests*bodySize/4 {
		t.Fatalf("%d message IDs keep %d bytes alive: the request bodies are retained", requests, grew)
	}
}
