package cell

import "testing"

func BenchmarkCellValueAlloc(b *testing.B) {
	var sink CellValue
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		switch i % 4 {
		case 0:
			sink = NewNumber(float64(i))
		case 1:
			sink = NewBool(i%2 == 0)
		case 2:
			sink = NewError(ErrNA)
		default:
			sink = NewString(uint32(i) + 1)
		}
	}
	_ = sink
}
