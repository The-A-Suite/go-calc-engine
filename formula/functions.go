package formula

import "sort"

// FunctionInfo describes one registered built-in function: its canonical name
// and accepted argument range. MaxArgs is -1 for variadic functions.
type FunctionInfo struct {
	Name    string
	MinArgs int
	MaxArgs int
}

// Functions returns every registered built-in function sorted by name. Names
// are unique (the registry maps a single id per name), so this is a stable
// description of the function table for callers such as editor autocomplete.
func Functions() []FunctionInfo {
	out := make([]FunctionInfo, 0, len(funcIndex))
	for name, id := range funcIndex {
		if int(id) >= len(funcTable) {
			continue
		}
		b := funcTable[id]
		out = append(out, FunctionInfo{Name: name, MinArgs: b.MinArgs, MaxArgs: b.MaxArgs})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
