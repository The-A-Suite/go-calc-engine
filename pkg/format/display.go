package format

import (
	"container/list"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// FormatColor identifies a color token in a format section. Named colors use
// Name (lower-case, for example "red"); indexed [ColorN] tokens use Index.
type FormatColor struct {
	Name  string `json:"name,omitempty"`
	Index int    `json:"index,omitempty"`
}

// IsZero reports whether no color token was present.
func (c FormatColor) IsZero() bool { return c.Name == "" && c.Index == 0 }

// String returns the color token name, or "colorN" for indexed colors.
func (c FormatColor) String() string {
	if c.Name != "" {
		return c.Name
	}
	if c.Index > 0 {
		return "color" + strconv.Itoa(c.Index)
	}
	return ""
}

// SectionKind identifies how a ;-delimited format section is interpreted.
type SectionKind uint8

const (
	// SectionNumber is a numeric section.
	SectionNumber SectionKind = iota
	// SectionDate is a date/time section.
	SectionDate
	// SectionText is a text section (containing '@').
	SectionText
	// SectionGeneral is the General format.
	SectionGeneral
)

// SectionMeta is structured presentation metadata for one format section.
type SectionMeta struct {
	Index      int         `json:"index"`
	Kind       SectionKind `json:"kind"`
	Condition  string      `json:"condition,omitempty"`  // raw condition expression such as ">=1000"; "" if unconditional
	Color      FormatColor `json:"color"`                // color token from [Red], [ColorN], ...
	FillChar   rune        `json:"fillChar,omitempty"`   // '*' fill character; 0 when absent
	FillBefore bool        `json:"fillBefore,omitempty"` // true when '*' occurs before the number body (prefix fill)
	Padding    int         `json:"padding,omitempty"`    // count of '_x' skip-width placeholders
}

// FormatMeta is the parsed metadata for a complete format pattern.
type FormatMeta struct {
	Pattern  string        `json:"pattern"`
	General  bool          `json:"general,omitempty"`
	Sections []SectionMeta `json:"sections"`
}

// UsesNegativeColor reports whether pattern formats negative values with a
// color token (for example [Red] in the negative section, or in the only
// section when a single section applies to all values).
func UsesNegativeColor(pattern string) bool {
	code := strings.TrimSpace(pattern)
	if code == "" || strings.EqualFold(code, "General") {
		return false
	}
	sections := splitSections(code)
	if len(sections) == 0 {
		return false
	}
	idx := 0
	if len(sections) >= 2 {
		idx = 1
	}
	return sectionHasColor(sections[idx])
}

// UsesParentheses reports whether pattern formats positive values (or all
// values when it has a single section) with parentheses.
func UsesParentheses(pattern string) bool {
	code := strings.TrimSpace(pattern)
	if code == "" || strings.EqualFold(code, "General") {
		return false
	}
	sections := splitSections(code)
	if len(sections) == 0 {
		return false
	}
	return sectionHasParentheses(sections[0])
}

func sectionHasColor(sec string) bool {
	r := []rune(sec)
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '"':
			i++
			for i < len(r) && r[i] != '"' {
				i++
			}
		case '\\', '_', '*':
			i++
		case '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return false
			}
			if _, ok := parseColorToken(b.String()); ok {
				return true
			}
			i = j
		}
	}
	return false
}

func sectionHasParentheses(sec string) bool {
	r := []rune(sec)
	open, close := false, false
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '"':
			i++
			for i < len(r) && r[i] != '"' {
				i++
			}
		case '\\', '_', '*':
			i++
		case '[':
			j := i + 1
			for j < len(r) && r[j] != ']' {
				j++
			}
			if j >= len(r) {
				return open && close
			}
			i = j
		case '(':
			open = true
		case ')':
			close = true
		}
	}
	return open && close
}

// DisplayOptions controls display rendering of numeric/date values.
type DisplayOptions struct {
	Width      int
	Locale     Locale
	DateSystem DateSystem
	Decimal    rune // 0 defaults to '.'
	Thousands  rune // 0 defaults to ',' (or '.' when Decimal is ',')
}

// DisplayResult is rendered display text paired with the selected section
// metadata and the parsed format pattern metadata.
type DisplayResult struct {
	Text   string      `json:"text"`
	Meta   SectionMeta `json:"meta"`
	Format FormatMeta  `json:"format"`
}

// CompiledFormat is an immutable parsed Excel format. It can be reused across
// cells and is what the bounded compiled-format cache stores.
type CompiledFormat struct {
	pattern string
	meta    FormatMeta
}

// ParseFormatMeta parses and validates pattern, returning structured metadata
// for each section (colors, accounting padding/fill, conditions, and kind).
func ParseFormatMeta(pattern string) (FormatMeta, error) {
	return parseFormatMeta(pattern)
}

func parseFormatMeta(pattern string) (FormatMeta, error) {
	if pattern == "" || strings.EqualFold(pattern, "General") {
		return FormatMeta{
			Pattern:  pattern,
			General:  true,
			Sections: []SectionMeta{{Index: 0, Kind: SectionGeneral}},
		}, nil
	}
	sections := splitSections(pattern)
	if len(sections) > 4 {
		return FormatMeta{}, fmt.Errorf("format: %d sections (max 4)", len(sections))
	}
	date := IsDatePattern(pattern)
	if date {
		ctx := resolveDateContext(pattern, English)
		if ctx.err != nil {
			return FormatMeta{}, ctx.err
		}
		for _, sec := range sections {
			if _, err := tokenizeDatePatternCtx(sec, ctx); err != nil {
				return FormatMeta{}, err
			}
		}
	} else {
		for _, sec := range sections {
			if _, ok, err := parseFraction(sec); err != nil {
				return FormatMeta{}, err
			} else if !ok {
				if _, err := parseSection(sec); err != nil {
					return FormatMeta{}, err
				}
			}
		}
	}
	meta := FormatMeta{Pattern: pattern, Sections: make([]SectionMeta, 0, len(sections))}
	for i, sec := range sections {
		sm, err := parseSectionMeta(sec, i, date)
		if err != nil {
			return FormatMeta{}, err
		}
		meta.Sections = append(meta.Sections, sm)
	}
	return meta, nil
}

func parseSectionMeta(sec string, index int, date bool) (SectionMeta, error) {
	sm := SectionMeta{Index: index, Kind: SectionNumber}
	if date {
		sm.Kind = SectionDate
	}
	r := []rune(sec)
	seenBody := false
	hasAt := false
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch c {
		case '"':
			i++
			for i < len(r) && r[i] != '"' {
				i++
			}
			if i >= len(r) {
				return sm, fmt.Errorf("format: unterminated quoted literal")
			}
		case '\\':
			if i+1 >= len(r) {
				return sm, fmt.Errorf("format: dangling escape")
			}
			i++
		case '_':
			sm.Padding++
			if i+1 < len(r) {
				i++
			}
		case '*':
			if i+1 < len(r) {
				if sm.FillChar == 0 {
					sm.FillChar = r[i+1]
					sm.FillBefore = !seenBody
				}
				i++
			}
		case '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return sm, fmt.Errorf("format: unterminated bracket token")
			}
			content := b.String()
			if col, ok := parseColorToken(content); ok {
				sm.Color = col
			} else if _, ok, err := parseCondition(content); err != nil {
				return sm, err
			} else if ok {
				sm.Condition = strings.TrimSpace(content)
			}
			i = j
		default:
			if c == '0' || c == '#' || c == '?' || c == '%' || c == '@' {
				seenBody = true
			}
			if c == '@' {
				hasAt = true
			}
			if date && isDateLetter(c) {
				seenBody = true
			}
		}
	}
	if !date {
		if hasAt {
			sm.Kind = SectionText
		} else {
			sm.Kind = SectionNumber
		}
	}
	return sm, nil
}

func parseColorToken(s string) (FormatColor, bool) {
	switch strings.ToLower(s) {
	case "black", "blue", "cyan", "green", "magenta", "red", "white", "yellow":
		return FormatColor{Name: strings.ToLower(s)}, true
	}
	if len(s) > 5 && strings.EqualFold(s[:5], "color") {
		n, err := strconv.Atoi(s[5:])
		if err == nil {
			if n > 0 {
				return FormatColor{Index: n}, true
			}
			return FormatColor{Name: strings.ToLower(s)}, true
		}
	}
	return FormatColor{}, false
}

func cloneFormatMeta(m FormatMeta) FormatMeta {
	out := m
	out.Sections = append([]SectionMeta(nil), m.Sections...)
	return out
}

// CompileFormat parses and validates pattern without using the cache.
func CompileFormat(pattern string) (*CompiledFormat, error) {
	meta, err := parseFormatMeta(pattern)
	if err != nil {
		return nil, err
	}
	return &CompiledFormat{pattern: pattern, meta: meta}, nil
}

// Pattern returns the original format pattern.
func (cf *CompiledFormat) Pattern() string { return cf.pattern }

// Meta returns a copy of the pattern's structured metadata.
func (cf *CompiledFormat) Meta() FormatMeta { return cloneFormatMeta(cf.meta) }

func (cf *CompiledFormat) selectedMeta(x float64) (SectionMeta, error) {
	if len(cf.meta.Sections) == 0 {
		return SectionMeta{}, nil
	}
	if cf.meta.General {
		return cf.meta.Sections[0], nil
	}
	idx, err := selectSectionIndex(splitSections(cf.pattern), x)
	if err != nil {
		return SectionMeta{}, err
	}
	if idx >= len(cf.meta.Sections) {
		idx = len(cf.meta.Sections) - 1
	}
	return cf.meta.Sections[idx], nil
}

// DisplayNumber renders x using the compiled format and returns the text plus
// structured section metadata. Date patterns route to the date renderer using
// opts.Locale/opts.DateSystem; numeric patterns honor opts.Decimal/opts.Thousands
// and width-aware '*' fill.
func (cf *CompiledFormat) DisplayNumber(x float64, opts DisplayOptions) (DisplayResult, error) {
	dec := opts.Decimal
	if dec == 0 {
		dec = '.'
	}
	thou := opts.Thousands
	if thou == 0 {
		if dec == ',' {
			thou = '.'
		} else {
			thou = ','
		}
	}
	var text string
	var err error
	switch {
	case cf.pattern == "":
		text = ""
	case strings.EqualFold(cf.pattern, "General"):
		text = General(x)
	case IsDatePattern(cf.pattern):
		text, err = DateLocaleSystem(x, cf.pattern, opts.Locale, opts.DateSystem)
	default:
		text, err = formatNumberSep(x, cf.pattern, opts.Width, string(dec), string(thou))
	}
	if err != nil {
		return DisplayResult{}, err
	}
	meta, err := cf.selectedMeta(x)
	if err != nil {
		return DisplayResult{}, err
	}
	return DisplayResult{Text: text, Meta: meta, Format: cf.Meta()}, nil
}

// DisplayText renders s with the compiled format's fourth (text) section.
func (cf *CompiledFormat) DisplayText(s string) (DisplayResult, error) {
	text, err := Text(s, cf.pattern)
	if err != nil {
		return DisplayResult{}, err
	}
	meta := SectionMeta{}
	if len(cf.meta.Sections) > 0 {
		idx := 0
		if len(cf.meta.Sections) >= 4 {
			idx = 3
		}
		meta = cf.meta.Sections[idx]
	}
	return DisplayResult{Text: text, Meta: meta, Format: cf.Meta()}, nil
}

// DisplayNumber renders x with pattern using the bounded compiled-format cache.
func DisplayNumber(x float64, pattern string, opts DisplayOptions) (DisplayResult, error) {
	cf, err := CompileFormatCached(pattern)
	if err != nil {
		return DisplayResult{}, err
	}
	return cf.DisplayNumber(x, opts)
}

// DisplayText renders s with pattern's text section using the compiled-format cache.
func DisplayText(s, pattern string) (DisplayResult, error) {
	cf, err := CompileFormatCached(pattern)
	if err != nil {
		return DisplayResult{}, err
	}
	return cf.DisplayText(s)
}

// DefaultFormatCacheSize is the default capacity of the compiled-format LRU cache.
const DefaultFormatCacheSize = 256

// FormatCacheStats reports compiled-format LRU cache counters.
type FormatCacheStats struct {
	Hits     int
	Misses   int
	Size     int
	Capacity int
}

type formatCacheEntry struct {
	pattern string
	cf      *CompiledFormat
}

type formatCache struct {
	mu     sync.Mutex
	cap    int
	ll     *list.List
	items  map[string]*list.Element
	hits   int
	misses int
}

func newFormatCache(capacity int) *formatCache {
	if capacity < 1 {
		capacity = DefaultFormatCacheSize
	}
	return &formatCache{
		cap:   capacity,
		ll:    list.New(),
		items: make(map[string]*list.Element),
	}
}

func (c *formatCache) trimLocked() {
	for c.ll.Len() > c.cap {
		back := c.ll.Back()
		if back == nil {
			return
		}
		entry := back.Value.(*formatCacheEntry)
		delete(c.items, entry.pattern)
		c.ll.Remove(back)
	}
}

func (c *formatCache) get(pattern string) (*CompiledFormat, error) {
	c.mu.Lock()
	if el, ok := c.items[pattern]; ok {
		c.hits++
		c.ll.MoveToFront(el)
		cf := el.Value.(*formatCacheEntry).cf
		c.mu.Unlock()
		return cf, nil
	}
	c.misses++
	c.mu.Unlock()

	cf, err := CompileFormat(pattern)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[pattern]; ok {
		c.ll.MoveToFront(el)
		return el.Value.(*formatCacheEntry).cf, nil
	}
	el := c.ll.PushFront(&formatCacheEntry{pattern: pattern, cf: cf})
	c.items[pattern] = el
	c.trimLocked()
	return cf, nil
}

var globalFormatCache = newFormatCache(DefaultFormatCacheSize)

// CompileFormatCached returns a cached compiled format, compiling it on a miss.
// The cache is a bounded LRU map (default 256 entries).
func CompileFormatCached(pattern string) (*CompiledFormat, error) {
	return globalFormatCache.get(pattern)
}

// SetCompiledFormatCacheSize changes the LRU capacity. Non-positive values
// restore DefaultFormatCacheSize; existing entries beyond the new capacity are
// evicted least-recently-used first.
func SetCompiledFormatCacheSize(n int) {
	if n <= 0 {
		n = DefaultFormatCacheSize
	}
	globalFormatCache.mu.Lock()
	globalFormatCache.cap = n
	globalFormatCache.trimLocked()
	globalFormatCache.mu.Unlock()
}

// ClearCompiledFormatCache empties the cache and resets hit/miss counters.
func ClearCompiledFormatCache() {
	globalFormatCache.mu.Lock()
	globalFormatCache.ll.Init()
	globalFormatCache.items = make(map[string]*list.Element)
	globalFormatCache.hits = 0
	globalFormatCache.misses = 0
	globalFormatCache.mu.Unlock()
}

// CompiledFormatCacheStats returns current LRU cache counters and capacity.
func CompiledFormatCacheStats() FormatCacheStats {
	globalFormatCache.mu.Lock()
	defer globalFormatCache.mu.Unlock()
	return FormatCacheStats{
		Hits:     globalFormatCache.hits,
		Misses:   globalFormatCache.misses,
		Size:     globalFormatCache.ll.Len(),
		Capacity: globalFormatCache.cap,
	}
}
