package cell

import (
	"math"
	"testing"
	"unsafe"
)

func TestCellValueSize(t *testing.T) {
	if got := unsafe.Sizeof(CellValue{}); got != 16 {
		t.Fatalf("CellValue size = %d bytes, want 16 (pointer-free layout)", got)
	}
}

func TestConstructorsValidate(t *testing.T) {
	values := []CellValue{
		NewEmpty(),
		NewNumber(42),
		NewBool(true),
		NewString(0),
		NewString(7),
		NewError(ErrDiv0),
		NewSlabValue(TypeArray, 1),
	}
	for _, v := range values {
		if err := Validate(v); err != nil {
			t.Errorf("Validate(%s) = %v", v.Type, err)
		}
	}
}

func TestNewNumberNormalizesNonFinite(t *testing.T) {
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		v := NewNumber(f)
		if v.Type != TypeError || v.Err != ErrNum {
			t.Errorf("NewNumber(%v) = %+v, want #NUM!", f, v)
		}
	}
}

func TestAssertStoredRejectsRuntimeValues(t *testing.T) {
	invalid := []CellValue{
		{Type: TypeOmitted},
		NewSlabValue(TypeArray, 1),
		NewSlabValue(TypeReference, 1),
		NewSlabValue(TypeLambda, 1),
		NewSlabValue(TypeEntity, 1),
	}
	for _, v := range invalid {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("expected panic storing %s", v.Type)
				}
			}()
			AssertStoredValid(v)
		}()
	}
}

func TestValidateRejectsDirtyEmpty(t *testing.T) {
	if err := Validate(CellValue{Type: TypeEmpty, Num: 1}); err == nil {
		t.Fatal("expected invariant violation for non-zero Num in empty")
	}
	if err := Validate(CellValue{Type: TypeError}); err == nil {
		t.Fatal("expected invariant violation for error without code")
	}
}
