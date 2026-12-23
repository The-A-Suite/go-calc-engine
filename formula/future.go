package formula

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
)

// wsFutureFunctions are modern worksheet functions Excel stores with the
// `_xlfn._xlws.` prefix in .xlsx formula text.
var wsFutureFunctions = map[string]bool{
	"FILTER": true, "SORT": true, "SORTBY": true, "UNIQUE": true,
	"SEQUENCE": true, "RANDARRAY": true, "SINGLE": true,
}

// fnFutureFunctions are post-2007 functions Excel stores with the `_xlfn.`
// prefix in .xlsx formula text.
var fnFutureFunctions = map[string]bool{
	"XLOOKUP": true, "XMATCH": true, "LET": true, "LAMBDA": true,
	"MAP": true, "REDUCE": true, "SCAN": true, "BYROW": true, "BYCOL": true,
	"MAKEARRAY": true, "ISOMITTED": true,
	"HSTACK": true, "VSTACK": true, "TOCOL": true, "TOROW": true,
	"WRAPCOLS": true, "WRAPROWS": true, "TAKE": true, "DROP": true,
	"EXPAND": true, "CHOOSECOLS": true, "CHOOSEROWS": true,
	"TEXTSPLIT": true, "TEXTBEFORE": true, "TEXTAFTER": true,
	"VALUETOTEXT": true, "ARRAYTOTEXT": true,
	"XIRR": true, "XNPV": true, "NETWORKDAYS.INTL": true, "WORKDAY.INTL": true,
	"DAYS": true, "IFNA": true, "IFS": true, "SWITCH": true,
	"MAXIFS": true, "MINIFS": true, "TEXTJOIN": true, "CONCAT": true,
	"STDEV.S": true, "STDEV.P": true, "VAR.S": true, "VAR.P": true,
	"PERCENTILE.INC": true, "PERCENTILE.EXC": true,
	"QUARTILE.INC": true, "QUARTILE.EXC": true,
	"RANK.EQ": true, "RANK.AVG": true, "MODE.SNGL": true, "MODE.MULT": true,
	"NORM.DIST": true, "NORM.INV": true, "NORM.S.DIST": true, "NORM.S.INV": true,
	"T.DIST": true, "T.INV": true, "CHISQ.DIST": true, "F.DIST": true,
	"FORECAST.LINEAR": true, "COVARIANCE.P": true, "COVARIANCE.S": true,
	"MUNIT":  true,
	"BITAND": true, "BITOR": true, "BITXOR": true, "BITLSHIFT": true, "BITRSHIFT": true,
	"ERF.PRECISE": true, "ERFC.PRECISE": true, "ISO.CEILING": true,
	"CEILING.PRECISE": true, "FLOOR.PRECISE": true, "ACOT": true, "ACOTH": true,
	"ASEC": true, "ASECH": true,
	"COT": true, "COTH": true, "SEC": true, "SECH": true, "CSC": true, "CSCH": true,
	"COMBINA": true, "PERMUTATIONA": true,
	"BETA.DIST": true, "BETA.INV": true, "BINOM.DIST": true, "BINOM.DIST.RANGE": true,
	"BINOM.INV": true, "CHISQ.DIST.RT": true, "CHISQ.INV": true, "CHISQ.INV.RT": true,
	"CHISQ.TEST": true, "CONFIDENCE.NORM": true, "CONFIDENCE.T": true, "EXPON.DIST": true,
	"F.DIST.RT": true, "F.INV": true, "F.INV.RT": true, "F.TEST": true,
	"GAMMALN.PRECISE": true, "GAMMA.DIST": true, "GAMMA.INV": true, "HYPGEOM.DIST": true,
	"LOGNORM.DIST": true, "LOGNORM.INV": true, "NEGBINOM.DIST": true, "POISSON.DIST": true,
	"T.DIST.RT": true, "T.DIST.2T": true, "T.INV.2T": true, "T.TEST": true,
	"WEIBULL.DIST": true, "Z.TEST": true, "SKEW.P": true,
	"PERCENTRANK.INC": true, "PERCENTRANK.EXC": true,
	"FORECAST.ETS": true, "FORECAST.ETS.CONFINT": true, "FORECAST.ETS.SEASONALITY": true,
	"FORECAST.ETS.STAT": true,
	"PDURATION":         true, "RRI": true, "STOCKHISTORY": true,
	"WEBSERVICE": true, "FILTERXML": true, "ENCODEURL": true,
	"ANCHORARRAY": true, "TRIMRANGE": true, "FIELDVALUE": true, "PY": true,
}

func futurePrefixFor(name string) string {
	if wsFutureFunctions[name] {
		return "_xlfn._xlws."
	}
	if fnFutureFunctions[name] {
		return "_xlfn."
	}
	return ""
}

// RestoreFuturePrefixes rewrites formula text for .xlsx output, adding Excel's
// `_xlfn.`/`_xlfn._xlws.` prefixes to modern functions that lack them. Existing
// prefixes are preserved unchanged. sheets is used to lex sheet-qualified
// references.
func RestoreFuturePrefixes(text string, sheet uint16, sheets SheetResolver) (string, error) {
	prefix := ""
	work := text
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	lex, err := NewLexerWithSheets(work, sheet, sheets)
	if err != nil {
		return "", err
	}
	var toks []Token
	for {
		tok, err := lex.Next()
		if err != nil {
			return "", err
		}
		if tok.Kind == TokEOF {
			break
		}
		toks = append(toks, tok)
	}
	type edit struct {
		start, end int
		text       string
	}
	var edits []edit
	for i, tok := range toks {
		if tok.Kind != TokIdent {
			continue
		}
		if i+1 >= len(toks) || toks[i+1].Kind != TokLParen {
			continue
		}
		end := tok.Pos
		for end < len(work) && isIdentPart(work[end]) {
			end++
		}
		raw := work[tok.Pos:end]
		upperRaw := strings.ToUpper(raw)
		if strings.HasPrefix(upperRaw, "_XLFN.") || strings.HasPrefix(upperRaw, "_XLWS.") {
			continue
		}
		p := futurePrefixFor(strings.ToUpper(tok.Text))
		if p == "" {
			continue
		}
		edits = append(edits, edit{tok.Pos, end, p + raw})
	}
	if len(edits) == 0 {
		return text, nil
	}
	var b strings.Builder
	b.WriteString(prefix)
	last := 0
	for _, e := range edits {
		b.WriteString(work[last:e.start])
		b.WriteString(e.text)
		last = e.end
	}
	b.WriteString(work[last:])
	return b.String(), nil
}

// FuncTableHash returns a stable 64-bit hash of the registered built-in
// function table (names, arities, and dispatch flags). It is embedded in
// .calcbin headers so caches built against a different function set are
// rejected cleanly.
func FuncTableHash() uint64 {
	entries := make([]string, 0, len(funcTable))
	for _, b := range funcTable {
		entries = append(entries, fmt.Sprintf("%s/%d/%d/%t/%t/%t/%t/%t",
			b.Name, b.MinArgs, b.MaxArgs, b.Lazy, b.RefArg0, b.RefArg1,
			b.ArrayAware, b.AcceptOmitted))
	}
	sort.Strings(entries)
	sum := sha256.Sum256([]byte(strings.Join(entries, "\n")))
	return binary.BigEndian.Uint64(sum[:8])
}

// FuncCount reports the number of registered built-in functions.
func FuncCount() int { return len(funcTable) }
