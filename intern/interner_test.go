package intern

import (
	"strings"
	"testing"
)

func TestInternStableAndReserved(t *testing.T) {
	in := New()
	if id := in.Intern(""); id != 0 {
		t.Fatalf("Intern(\"\") = %d, want 0", id)
	}
	a := in.Intern("hello")
	b := in.Intern("hello")
	if a != b {
		t.Fatalf("unstable IDs: %d vs %d", a, b)
	}
	if a == 0 {
		t.Fatal("non-empty string must have non-zero ID")
	}
	if got := in.Get(a); got != "hello" {
		t.Fatalf("Get = %q", got)
	}
	if got := in.Get(9999); got != "" {
		t.Fatalf("unknown ID should resolve to empty, got %q", got)
	}
}

func TestInternerReuseAndMemoryEstimate(t *testing.T) {
	in := New()
	a := in.Intern("alpha")
	b := in.Intern("beta")
	c := in.Intern("gamma")
	if in.EstimatedOverheadBytes() <= 0 {
		t.Fatal("EstimatedOverheadBytes = 0")
	}
	if in.MemoryBytes() != in.Bytes()+in.EstimatedOverheadBytes() {
		t.Fatalf("MemoryBytes = %d, want payload+overhead", in.MemoryBytes())
	}
	if freed := in.SweepEpoch(2, func(id uint32) bool { return id == a }); freed != 2 {
		t.Fatalf("SweepEpoch freed %d, want 2", freed)
	}
	d := in.Intern("delta")
	e := in.Intern("epsilon")
	if d != c || e != b {
		t.Fatalf("reused IDs = %d,%d, want freed slots %d,%d", d, e, c, b)
	}
	if in.Len() != 4 {
		t.Fatalf("Len = %d, want 4", in.Len())
	}
	if in.Get(a) != "alpha" || in.Get(d) != "delta" || in.Get(e) != "epsilon" {
		t.Fatalf("Get mismatch: %q %q %q", in.Get(a), in.Get(d), in.Get(e))
	}
	if got, want := in.Bytes(), int64(len("alpha")+len("delta")+len("epsilon")); got != want {
		t.Fatalf("Bytes = %d, want %d", got, want)
	}
	if again := in.Intern("delta"); again != d {
		t.Fatalf("Intern(delta) = %d, want %d", again, d)
	}
}

func TestInternerCeilingEpochAndSweep(t *testing.T) {
	in := New()
	in.SetMaxBytes(16)
	if got := in.MaxBytes(); got != 16 {
		t.Fatalf("MaxBytes = %d, want 16", got)
	}
	in.SetEpoch(1)
	a, ok := in.TryIntern("aaaa")
	if !ok || a == 0 {
		t.Fatalf("TryIntern(aaaa) = %d, %v", a, ok)
	}
	b, ok := in.TryIntern("bbbb")
	if !ok {
		t.Fatal("TryIntern(bbbb) failed")
	}
	if in.Bytes() != 8 {
		t.Fatalf("Bytes = %d, want 8", in.Bytes())
	}
	if in.LastSeen(a) != 1 {
		t.Fatalf("LastSeen(a) = %d, want 1", in.LastSeen(a))
	}
	if _, ok := in.TryIntern("cccccccccc"); ok {
		t.Fatal("over-ceiling allocation succeeded")
	}
	if again, ok := in.TryIntern("aaaa"); !ok || again != a {
		t.Fatalf("existing entry did not resolve over ceiling: %d, %v", again, ok)
	}
	c, ok := in.TryIntern("cccccccc")
	if !ok || in.Bytes() != 16 {
		t.Fatalf("TryIntern(cccccccc) = %d, %v, Bytes = %d", c, ok, in.Bytes())
	}
	if in.Len() != 4 {
		t.Fatalf("Len = %d, want 4", in.Len())
	}

	in.SetEpoch(2)
	freed := in.SweepEpoch(2, func(id uint32) bool { return id == a })
	if freed != 2 {
		t.Fatalf("SweepEpoch freed %d, want 2", freed)
	}
	if in.Get(b) != "" || in.Get(c) != "" {
		t.Fatal("swept IDs still resolve")
	}
	if in.Get(a) != "aaaa" {
		t.Fatalf("live ID lost: %q", in.Get(a))
	}
	if in.Bytes() != 4 || in.Len() != 2 {
		t.Fatalf("after sweep Bytes=%d Len=%d, want 4/2", in.Bytes(), in.Len())
	}
	if in.LastSeen(a) != 2 {
		t.Fatalf("LastSeen(a) = %d, want 2", in.LastSeen(a))
	}
	if id := in.Intern("dddd"); id == 0 {
		t.Fatal("allocation after sweep failed")
	}

	in.SetMaxBytes(0)
	if got := in.MaxBytes(); got != MaxInternedBytes {
		t.Fatalf("reset MaxBytes = %d, want %d", got, MaxInternedBytes)
	}

	limited := New()
	limited.SetMaxBytes(100)
	limited.TryIntern(strings.Repeat("x", 84))
	if limited.NeedsSweep() {
		t.Fatal("NeedsSweep true below 85%")
	}
	limited.TryIntern(strings.Repeat("y", 2))
	if !limited.NeedsSweep() {
		t.Fatal("NeedsSweep false at/above 85%")
	}
}
