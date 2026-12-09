package stepcache

import "testing"

func TestStepCacheSessionIsolationAndReset(t *testing.T) {
	tr := NewTracker(true, 4096)
	payload := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`)

	repA1, _, _ := tr.InspectRequest("sess-A", "openai", "gpt-4o", payload)
	repB1, _, _ := tr.InspectRequest("sess-B", "openai", "gpt-4o", payload)
	repA2, _, _ := tr.InspectRequest("sess-A", "openai", "gpt-4o", payload)
	if repA1 || repB1 {
		t.Fatalf("first turn in distinct sessions must not collide: A1=%v B1=%v", repA1, repB1)
	}
	if !repA2 {
		t.Fatalf("expected repeat within sess-A")
	}

	tr.Reset()
	repA3, _, _ := tr.InspectRequest("sess-A", "openai", "gpt-4o", payload)
	if repA3 {
		t.Fatalf("expected cache cleared after Reset()")
	}
}

func TestCacheBreakDetectors(t *testing.T) {
	tr := NewTracker(true, 4096)
	t1 := []byte(`{"model":"gpt-4o","tools":[{"type":"function","function":{"name":"a"}}],"messages":[{"role":"system","content":"sys v1"},{"role":"user","content":"step 1"},{"role":"assistant","content":"ok 1"}]}`)
	_, _, b1 := tr.InspectRequest("s1", "openai", "gpt-4o", t1)
	if b1.Count != 0 {
		t.Fatalf("turn 1 should have 0 cache breaks, got %+v", b1)
	}

	t2 := []byte(`{"model":"gpt-4o","tools":[{"type":"function","function":{"name":"b"}}],"messages":[{"role":"system","content":"sys v2"},{"role":"user","content":"step 1"},{"role":"assistant","content":"ok 1 MUTATED"},{"role":"user","content":"step 2"}]}`)
	_, _, b2 := tr.InspectRequest("s1", "openai", "gpt-4o", t2)
	if !b2.SystemDrift || !b2.ToolsDrift || !b2.PrefixMutation || b2.Count != 3 {
		t.Fatalf("expected all 3 cache-break detectors to fire, got %+v", b2)
	}
}
