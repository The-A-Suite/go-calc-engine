// Package cell defines Excel cell coordinates, typed cell values, error codes,
// coercions, comparisons, and date-system serial conversions.
package cell

import (
	"fmt"
	"math"
)

// ValueType is the discriminant of a CellValue.
type ValueType uint8

const (
	TypeEmpty ValueType = iota
	TypeNumber
	TypeBool
	TypeString
	TypeError
	TypeArray
	TypeReference // First-class unevaluated RangeView / MultiAreaRef
	TypeLambda
	TypeEntity
	TypeOmitted // Only inside LAMBDA call frames; forbidden in stored cells
)

// String returns a diagnostic name for the value type.
func (t ValueType) String() string {
	switch t {
	case TypeEmpty:
		return "empty"
	case TypeNumber:
		return "number"
	case TypeBool:
		return "bool"
	case TypeString:
		return "string"
	case TypeError:
		return "error"
	case TypeArray:
		return "array"
	case TypeReference:
		return "reference"
	case TypeLambda:
		return "lambda"
	case TypeEntity:
		return "entity"
	case TypeOmitted:
		return "omitted"
	}
	return "unknown"
}

// ErrorCode is an Excel spreadsheet error.
type ErrorCode uint8

const (
	ErrNone ErrorCode = iota
	ErrNull
	ErrDiv0
	ErrValue
	ErrRef
	ErrName
	ErrNum
	ErrNA
	ErrGettingData
	ErrSpill
	ErrCalc
	ErrBlocked
	ErrUnknown
	ErrField
	ErrConnect
)

// Literal returns the canonical Excel error literal ("" for ErrNone).
func (e ErrorCode) Literal() string {
	switch e {
	case ErrNull:
		return "#NULL!"
	case ErrDiv0:
		return "#DIV/0!"
	case ErrValue:
		return "#VALUE!"
	case ErrRef:
		return "#REF!"
	case ErrName:
		return "#NAME?"
	case ErrNum:
		return "#NUM!"
	case ErrNA:
		return "#N/A"
	case ErrGettingData:
		return "#GETTING_DATA"
	case ErrSpill:
		return "#SPILL!"
	case ErrCalc:
		return "#CALC!"
	case ErrBlocked:
		return "#BLOCKED!"
	case ErrUnknown:
		return "#UNKNOWN!"
	case ErrField:
		return "#FIELD!"
	case ErrConnect:
		return "#CONNECT!"
	}
	return ""
}

// String returns the Excel error literal, or "<none>" for ErrNone.
func (e ErrorCode) String() string {
	if e == ErrNone {
		return "<none>"
	}
	return e.Literal()
}

// ErrFromLiteral maps an Excel error literal to its code.
func ErrFromLiteral(s string) (ErrorCode, bool) {
	switch s {
	case "#NULL!":
		return ErrNull, true
	case "#DIV/0!":
		return ErrDiv0, true
	case "#VALUE!":
		return ErrValue, true
	case "#REF!":
		return ErrRef, true
	case "#NAME?":
		return ErrName, true
	case "#NUM!":
		return ErrNum, true
	case "#N/A":
		return ErrNA, true
	case "#GETTING_DATA":
		return ErrGettingData, true
	case "#SPILL!":
		return ErrSpill, true
	case "#CALC!":
		return ErrCalc, true
	case "#BLOCKED!":
		return ErrBlocked, true
	case "#UNKNOWN!":
		return ErrUnknown, true
	case "#FIELD!":
		return ErrField, true
	case "#CONNECT!":
		return ErrConnect, true
	}
	return ErrNone, false
}

// CellValue is a 16-byte, pointer-free value struct (zero GC scan cost).
type CellValue struct {
	Type   ValueType // 1 byte
	Err    ErrorCode // 1 byte
	Bool   bool      // 1 byte
	_      byte      // explicit alignment padding
	Handle uint32    // StrID for TypeString (0 = ""); packed SlabHandle for slab types
	Num    float64   // IEEE 754 float64 (also dates as serial numbers)
}

// NewEmpty returns the canonical empty value.
func NewEmpty() CellValue { return CellValue{} }

// NewNumber returns a numeric value. NaN/Inf are not representable and
// collapse to #NUM! per §5.3.
func NewNumber(f float64) CellValue {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return NewError(ErrNum)
	}
	return CellValue{Type: TypeNumber, Num: f}
}

// NewBool returns a logical value.
func NewBool(b bool) CellValue { return CellValue{Type: TypeBool, Bool: b} }

// NewString returns a string value by interned ID (0 = "").
func NewString(id uint32) CellValue { return CellValue{Type: TypeString, Handle: id} }

// NewError returns an error value. ErrNone is a caller bug.
func NewError(code ErrorCode) CellValue {
	if code == ErrNone {
		panic("cell: NewError(ErrNone)")
	}
	return CellValue{Type: TypeError, Err: code}
}

// NewSlabValue returns a slab-backed value (array/reference/lambda/entity).
func NewSlabValue(t ValueType, handle uint32) CellValue {
	switch t {
	case TypeArray, TypeReference, TypeLambda, TypeEntity:
	default:
		panic("cell: NewSlabValue requires a slab-backed type")
	}
	if handle == 0 {
		panic("cell: NewSlabValue with NullHandle")
	}
	return CellValue{Type: t, Handle: handle}
}

// IsError reports whether v is a spreadsheet error.
func (v CellValue) IsError() bool { return v.Type == TypeError }

// Validate checks the active-field invariants for v.
func Validate(v CellValue) error {
	zeroNum := math.Float64bits(v.Num) == 0
	switch v.Type {
	case TypeEmpty:
		if v.Err != ErrNone || v.Bool || v.Handle != 0 || !zeroNum {
			return fmt.Errorf("empty cell has non-zero fields: %+v", v)
		}
	case TypeNumber:
		if v.Err != ErrNone || v.Bool || v.Handle != 0 {
			return fmt.Errorf("number has non-zero discriminator fields: %+v", v)
		}
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			return fmt.Errorf("number holds NaN/Inf: %+v", v)
		}
	case TypeBool:
		if v.Err != ErrNone || v.Handle != 0 || !zeroNum {
			return fmt.Errorf("bool has non-zero fields: %+v", v)
		}
	case TypeString:
		if v.Err != ErrNone || v.Bool || !zeroNum {
			return fmt.Errorf("string has non-zero fields: %+v", v)
		}
	case TypeError:
		if v.Err == ErrNone || v.Bool || v.Handle != 0 || !zeroNum {
			return fmt.Errorf("error has invalid fields: %+v", v)
		}
	case TypeArray, TypeReference, TypeLambda, TypeEntity:
		if v.Err != ErrNone || v.Bool || v.Handle == 0 || !zeroNum {
			return fmt.Errorf("slab value has invalid fields: %+v", v)
		}
	case TypeOmitted:
		if v.Err != ErrNone || v.Bool || v.Handle != 0 || !zeroNum {
			return fmt.Errorf("omitted has non-zero fields: %+v", v)
		}
	default:
		return fmt.Errorf("unknown value type %d", v.Type)
	}
	return nil
}

// AssertValid panics if v violates the CellValue invariants.
func AssertValid(v CellValue) {
	if err := Validate(v); err != nil {
		panic("cell: invariant violation: " + err.Error())
	}
}

// AssertStoredValid additionally rejects runtime-only values (TypeArray,
// TypeReference, TypeLambda, TypeEntity) and TypeOmitted, which must never be
// stored in a tile cell or array element.
func AssertStoredValid(v CellValue) {
	AssertValid(v)
	switch v.Type {
	case TypeOmitted:
		panic("cell: TypeOmitted must not be stored")
	case TypeArray, TypeReference, TypeLambda, TypeEntity:
		panic("cell: runtime slab value must not be stored")
	}
}
