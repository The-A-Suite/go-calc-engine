package formula

import "testing"

func TestFunctionsListsRegisteredBuiltins(t *testing.T) {
	all := Functions()
	if len(all) == 0 {
		t.Fatal("Functions() returned no entries")
	}
	if len(all) != FuncCount() {
		// FuncCount counts registrations; overrides can leave stale rows behind.
		t.Logf("Functions() = %d, FuncCount() = %d", len(all), FuncCount())
	}
	seen := make(map[string]bool, len(all))
	prev := ""
	byName := make(map[string]FunctionInfo, len(all))
	for _, f := range all {
		if f.Name == "" {
			t.Fatal("Functions() returned an empty name")
		}
		if seen[f.Name] {
			t.Fatalf("duplicate function name %q", f.Name)
		}
		if f.Name < prev {
			t.Fatalf("Functions() not sorted: %q after %q", f.Name, prev)
		}
		prev = f.Name
		seen[f.Name] = true
		if f.MaxArgs >= 0 && f.MinArgs > f.MaxArgs {
			t.Fatalf("%s has MinArgs %d > MaxArgs %d", f.Name, f.MinArgs, f.MaxArgs)
		}
		byName[f.Name] = f
	}

	sum, ok := byName["SUM"]
	if !ok {
		t.Fatal("SUM missing from Functions()")
	}
	if sum.MinArgs != 1 || sum.MaxArgs != -1 {
		t.Fatalf("SUM arity = %d..%d, want 1..-1", sum.MinArgs, sum.MaxArgs)
	}
	if _, b, ok := LookupBuiltin("sum"); !ok || b.Name != "SUM" || b.MinArgs != sum.MinArgs || b.MaxArgs != sum.MaxArgs {
		t.Fatalf("LookupBuiltin(sum) mismatch")
	}
	if _, ok := byName["SUMIF"]; !ok {
		t.Fatal("SUMIF missing from Functions()")
	}
}
