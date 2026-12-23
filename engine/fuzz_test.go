package engine

import (
	"fmt"
	"math/bits"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

type prodFuzzFormula struct {
	text     string
	epochDep bool
}

var prodFuzzFormulas = []prodFuzzFormula{
	{text: "=1+2*3"},
	{text: "=A1+B1"},
	{text: "=A1"},
	{text: "=SUM(A1:C3)"},
	{text: "=COUNTA(A1:C3)"},
	{text: "=IF(A1>0,B1,C1)"},
	{text: "=IFERROR(A1/B1,0)"},
	{text: `=IF(A1="","",LEN(A1))`},
	{text: "=INDEX(A1:C3,1,1)"},
	{text: "=INDIRECT(\"A1\")", epochDep: true},
	{text: "=OFFSET(A1,0,0,2,2)", epochDep: true},
	{text: "=SEQUENCE(3,2)"},
	{text: "=FILTER(SEQUENCE(6,1),SEQUENCE(6,1)>2)"},
	{text: "=SORT(SEQUENCE(4,1),1,-1)"},
	{text: "=LET(x,A1+1,x*x)"},
	{text: "=LET(f,LAMBDA(x,x+1),f(A1))"},
	{text: "=MAP(SEQUENCE(3,1),LAMBDA(x,x*2))"},
	{text: "=A1#"},
	{text: "=RAND()", epochDep: true},
	{text: "=RANDBETWEEN(1,10)", epochDep: true},
	{text: "=RANDARRAY(2,2)", epochDep: true},
	{text: "=NOW()", epochDep: true},
	{text: "=TODAY()", epochDep: true},
	{text: "=DATE(2024,1,1)+A1"},
	{text: "=N(A1)+VALUE(\"2\")"},
	{text: "=IFERROR(1/0,-1)"},
	{text: "=NA()"},
	{text: "=IF("},
}

var prodFuzzStrings = []string{"alpha", "beta", "", "x1", "3"}

func prodFuzzErrSig(err error) string {
	if err == nil {
		return "ok"
	}
	return "err:" + err.Error()
}

func prodFuzzValue(w *Workbook, a, b byte) cell.CellValue {
	switch a % 5 {
	case 0:
		return cell.NewNumber(float64(int(b%17) - 8))
	case 1:
		return cell.NewString(w.Intern(prodFuzzStrings[int(b)%len(prodFuzzStrings)]))
	case 2:
		return cell.NewBool(b%2 == 0)
	case 3:
		if b%2 == 0 {
			return cell.NewError(cell.ErrNA)
		}
		return cell.NewError(cell.ErrDiv0)
	default:
		return cell.NewEmpty()
	}
}

// prodFuzzApply performs one fuzz operation and returns a deterministic
// outcome signature so both worker configurations can be compared.
func prodFuzzApply(w *Workbook, op, a, b byte) string {
	row := uint32(a % 10)
	col := uint32(b % 6)
	c := cell.MakeCoord(0, row, col)
	switch op {
	case 0:
		return prodFuzzErrSig(w.SetValue(c, prodFuzzValue(w, a, b)))
	case 1:
		f := prodFuzzFormulas[int(a+b)%len(prodFuzzFormulas)]
		return prodFuzzErrSig(w.SetFormula(c, f.text))
	case 2:
		f := prodFuzzFormulas[int(a)%len(prodFuzzFormulas)]
		rows := int(b%3) + 1
		cols := int(a%3) + 1
		return prodFuzzErrSig(w.SetArrayFormula(c, f.text, rows, cols))
	case 3:
		return prodFuzzErrSig(w.InsertRows(0, uint32(a%6), uint32(b%2)+1))
	case 4:
		return prodFuzzErrSig(w.DeleteRows(0, uint32(a%6), uint32(b%2)+1))
	case 5:
		return prodFuzzErrSig(w.InsertCols(0, uint32(a%6), uint32(b%2)+1))
	case 6:
		return prodFuzzErrSig(w.DeleteCols(0, uint32(a%6), uint32(b%2)+1))
	case 7:
		if w.Undo() {
			return "undo:1"
		}
		return "undo:0"
	case 8:
		if w.Redo() {
			return "redo:1"
		}
		return "redo:0"
	case 9:
		return prodFuzzErrSig(func() error {
			_, err := w.Calculate()
			return err
		}())
	case 10:
		mode := CalcManual
		if a%2 == 1 {
			mode = CalcAuto
		}
		w.SetCalcMode(mode)
		return fmt.Sprintf("mode:%d", mode)
	default:
		seed := uint64(a)<<8 | uint64(b)
		w.SetSeed(seed)
		return fmt.Sprintf("seed:%d", seed)
	}
}

func prodFuzzValueDiff(a, b *Snapshot, va, vb cell.CellValue) string {
	if va.Type != vb.Type {
		return fmt.Sprintf("type %d vs %d", va.Type, vb.Type)
	}
	switch va.Type {
	case cell.TypeEmpty:
		return ""
	case cell.TypeNumber:
		if va.Num != vb.Num {
			return fmt.Sprintf("number %v vs %v", va.Num, vb.Num)
		}
	case cell.TypeBool:
		if va.Bool != vb.Bool {
			return fmt.Sprintf("bool %v vs %v", va.Bool, vb.Bool)
		}
	case cell.TypeError:
		if va.Err != vb.Err {
			return fmt.Sprintf("error %v vs %v", va.Err, vb.Err)
		}
	case cell.TypeString:
		sa, sb := a.In.Get(va.Handle), b.In.Get(vb.Handle)
		if sa != sb {
			return fmt.Sprintf("string %q vs %q", sa, sb)
		}
	default:
		if va.Handle != vb.Handle {
			return fmt.Sprintf("handle %d vs %d", va.Handle, vb.Handle)
		}
	}
	return ""
}

func prodFuzzTileDiff(from, to *Snapshot) string {
	for key, tile := range from.Tiles {
		baseR := key.TileRow() * storage.TileSize
		baseC := key.TileCol() * storage.TileSize
		for w := 0; w < len(tile.PopulatedMask); w++ {
			mask := tile.PopulatedMask[w]
			for mask != 0 {
				bit := bits.TrailingZeros64(mask)
				mask &^= 1 << uint(bit)
				idx := w*64 + bit
				coord := cell.MakeCoord(
					key.Sheet(),
					baseR+uint32(idx/storage.TileSize),
					baseC+uint32(idx%storage.TileSize),
				)
				if diff := prodFuzzValueDiff(from, to, tile.Cells[idx], to.CellAt(coord)); diff != "" {
					return fmt.Sprintf("coord %v: %s", coord, diff)
				}
			}
		}
	}
	return ""
}

func prodFuzzSnapshotDiff(sa, sb *Snapshot) string {
	if len(sa.Sheets) != len(sb.Sheets) {
		return fmt.Sprintf("sheet count %d vs %d", len(sa.Sheets), len(sb.Sheets))
	}
	for i := range sa.Sheets {
		if sa.Sheets[i] != sb.Sheets[i] {
			return fmt.Sprintf("sheet %d %+v vs %+v", i, sa.Sheets[i], sb.Sheets[i])
		}
	}
	if len(sa.Formulas) != len(sb.Formulas) {
		return fmt.Sprintf("formula count %d vs %d", len(sa.Formulas), len(sb.Formulas))
	}
	for c, id := range sa.Formulas {
		tb, ok := sb.FormulaText(c)
		if !ok || tb != sa.In.Get(id) {
			return fmt.Sprintf("formula at %v: %q vs %q (%v)", c, sa.In.Get(id), tb, ok)
		}
	}
	if len(sa.OpaqueFormulas) != len(sb.OpaqueFormulas) {
		return fmt.Sprintf("opaque formula count %d vs %d", len(sa.OpaqueFormulas), len(sb.OpaqueFormulas))
	}
	for c := range sa.OpaqueFormulas {
		ta, _ := sa.FormulaText(c)
		tb, ok := sb.FormulaText(c)
		if !ok || ta != tb {
			return fmt.Sprintf("opaque formula at %v: %q vs %q (%v)", c, ta, tb, ok)
		}
	}
	if diff := prodFuzzTileDiff(sa, sb); diff != "" {
		return diff
	}
	if diff := prodFuzzTileDiff(sb, sa); diff != "" {
		return diff
	}
	if len(sa.Spills) != len(sb.Spills) {
		return fmt.Sprintf("spill count %d vs %d", len(sa.Spills), len(sb.Spills))
	}
	for c, ra := range sa.Spills {
		rb, ok := sb.Spills[c]
		if !ok || ra != rb {
			return fmt.Sprintf("spill at %v: %+v vs %+v (%v)", c, ra, rb, ok)
		}
	}
	if len(sa.ArrayRefs) != len(sb.ArrayRefs) {
		return fmt.Sprintf("array count %d vs %d", len(sa.ArrayRefs), len(sb.ArrayRefs))
	}
	for c, ra := range sa.ArrayRefs {
		rb, ok := sb.ArrayRefs[c]
		if !ok || ra != rb {
			return fmt.Sprintf("array at %v: %+v vs %+v (%v)", c, ra, rb, ok)
		}
	}
	if len(sa.SpillBlockers) != len(sb.SpillBlockers) {
		return fmt.Sprintf("blocker count %d vs %d", len(sa.SpillBlockers), len(sb.SpillBlockers))
	}
	for c, ba := range sa.SpillBlockers {
		bb, ok := sb.SpillBlockers[c]
		if !ok || ba != bb {
			return fmt.Sprintf("blocker at %v: %v vs %v (%v)", c, ba, bb, ok)
		}
	}
	return ""
}

func prodFuzzWorkbookDiff(wa, wb *Workbook) string {
	return prodFuzzSnapshotDiff(wa.PublishSnapshot(), wb.PublishSnapshot())
}

// FuzzFormulaEngine drives random formula/edit/spill/undo/redo sequences on a
// 1-worker and an 8-worker workbook, asserting identical outcomes and cell
// state, deterministic seeded RNG/clock evaluation, and incremental-vs-cold
// recalculation parity.
func FuzzFormulaEngine(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 1, 0, 0, 2, 0, 9, 0, 0})
	f.Add([]byte{1, 11, 0, 1, 0, 6, 9, 0, 0, 7, 0, 0, 8, 0, 0})
	f.Add([]byte{10, 11, 0, 1, 17, 1, 1, 0, 0, 9, 0, 0})
	f.Add([]byte{1, 0, 0, 9, 0, 0, 7, 0, 0, 8, 0, 0, 4, 0, 0, 9, 0, 0})
	f.Add([]byte("221220700290"))
	f.Add([]byte("A00100700700800800"))
	f.Add([]byte{50, 16, 48, 88, 48, 48, 50, 55, 48})
	f.Add([]byte{50, 41, 48, 49, 0, 97, 48, 122, 49})
	f.Add([]byte{49, 48, 48, 65, 48, 49, 50, 57, 50})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 48 {
			data = data[:48]
		}
		fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		var seedVal uint64
		if len(data) > 0 {
			seedVal = uint64(data[0])
		}
		wa := New()
		wb := New()
		wa.SetWorkers(1)
		wb.SetWorkers(8)
		for _, w := range []*Workbook{wa, wb} {
			w.SetClock(func() time.Time { return fixed })
			w.SetSeed(seedVal)
		}
		epochDep := false
		nops := len(data) / 3
		if nops > 12 {
			nops = 12
		}
		for i := 0; i < nops; i++ {
			op := data[i*3] % 12
			a := data[i*3+1]
			b := data[i*3+2]
			if op == 1 || op == 2 {
				idx := int(a) % len(prodFuzzFormulas)
				if op == 1 {
					idx = int(a+b) % len(prodFuzzFormulas)
				}
				if prodFuzzFormulas[idx].epochDep {
					epochDep = true
				}
			}
			ra := prodFuzzApply(wa, op, a, b)
			rb := prodFuzzApply(wb, op, a, b)
			if ra != rb {
				t.Fatalf("op %d (%d,%d) outcome mismatch: 1-worker %q vs 8-worker %q", op, a, b, ra, rb)
			}
		}
		errA := prodFuzzErrSig(func() error {
			_, err := wa.Calculate()
			return err
		}())
		errB := prodFuzzErrSig(func() error {
			_, err := wb.Calculate()
			return err
		}())
		if errA != errB {
			t.Fatalf("final Calculate mismatch: %q vs %q", errA, errB)
		}
		if diff := prodFuzzWorkbookDiff(wa, wb); diff != "" {
			t.Fatalf("1-worker vs 8-worker state mismatch: %s (data=%v)", diff, data)
		}
		if !epochDep {
			before := wa.PublishSnapshot()
			if _, err := wa.RecalculateTables(); err != nil {
				t.Fatalf("RecalculateTables: %v", err)
			}
			after := wa.PublishSnapshot()
			if diff := prodFuzzSnapshotDiff(before, after); diff != "" {
				t.Fatalf("incremental vs cold parity mismatch: %s (data=%v)", diff, data)
			}
		}
	})
}
