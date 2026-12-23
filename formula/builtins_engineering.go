package formula

import (
	"math"
	"math/cmplx"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ---------------------------------------------------------------------------
// Bitwise functions
// ---------------------------------------------------------------------------

const maxBitValue = float64(1<<48 - 1)

func (vm *VM) bitArg(v Value) (uint64, *cell.CellValue) {
	f, errv := vm.numOf(v)
	if errv != nil {
		return 0, errv
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > maxBitValue || f != math.Trunc(f) {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return uint64(f), nil
}

func (vm *VM) bitShiftArg(v Value) (int, *cell.CellValue) {
	f, errv := vm.numOf(v)
	if errv != nil {
		return 0, errv
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	n := math.Trunc(f)
	if math.Abs(n) > 53 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return int(n), nil
}

func bitBinary(vm *VM, args []Value, op func(a, b uint64) uint64) cell.CellValue {
	a, errv := vm.bitArg(args[0])
	if errv != nil {
		return *errv
	}
	b, errv := vm.bitArg(args[1])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(float64(op(a, b)))
}

func builtinBitAnd(vm *VM, args []Value) cell.CellValue {
	return bitBinary(vm, args, func(a, b uint64) uint64 { return a & b })
}

func builtinBitOr(vm *VM, args []Value) cell.CellValue {
	return bitBinary(vm, args, func(a, b uint64) uint64 { return a | b })
}

func builtinBitXor(vm *VM, args []Value) cell.CellValue {
	return bitBinary(vm, args, func(a, b uint64) uint64 { return a ^ b })
}

func builtinBitLShift(vm *VM, args []Value) cell.CellValue {
	n, errv := vm.bitArg(args[0])
	if errv != nil {
		return *errv
	}
	shift, errv := vm.bitShiftArg(args[1])
	if errv != nil {
		return *errv
	}
	var out uint64
	if shift >= 0 {
		out = n << uint(shift)
	} else {
		out = n >> uint(-shift)
	}
	if out > uint64(maxBitValue) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(float64(out))
}

func builtinBitRShift(vm *VM, args []Value) cell.CellValue {
	n, errv := vm.bitArg(args[0])
	if errv != nil {
		return *errv
	}
	shift, errv := vm.bitShiftArg(args[1])
	if errv != nil {
		return *errv
	}
	var out uint64
	if shift >= 0 {
		out = n >> uint(shift)
	} else {
		out = n << uint(-shift)
	}
	if out > uint64(maxBitValue) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(float64(out))
}

// ---------------------------------------------------------------------------
// Base conversion functions
// ---------------------------------------------------------------------------

type baseSpec struct {
	radix      int
	chars      int
	signedBits uint
}

var (
	binBase = baseSpec{radix: 2, chars: 10, signedBits: 10}
	octBase = baseSpec{radix: 8, chars: 10, signedBits: 30}
	hexBase = baseSpec{radix: 16, chars: 10, signedBits: 40}
)

func baseDigit(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	}
	return 0, false
}

func parseSignedBase(s string, spec baseSpec) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > spec.chars {
		return 0, false
	}
	var u uint64
	for i := 0; i < len(s); i++ {
		d, ok := baseDigit(s[i])
		if !ok || d >= spec.radix {
			return 0, false
		}
		u = u*uint64(spec.radix) + uint64(d)
	}
	limit := uint64(1) << spec.signedBits
	if u >= limit {
		return 0, false
	}
	half := uint64(1) << (spec.signedBits - 1)
	if u >= half {
		return int64(u) - int64(limit), true
	}
	return int64(u), true
}

func formatSignedBase(v int64, spec baseSpec, places int, hasPlaces bool) (string, cell.ErrorCode) {
	half := int64(1) << (spec.signedBits - 1)
	if v < -half || v >= half {
		return "", cell.ErrNum
	}
	negative := v < 0
	var u uint64
	if negative {
		u = uint64(v) + (uint64(1) << spec.signedBits)
	} else {
		u = uint64(v)
	}
	digits := "0123456789ABCDEF"
	var buf [10]byte
	pos := len(buf)
	if u == 0 {
		pos--
		buf[pos] = '0'
	} else {
		for u > 0 {
			pos--
			buf[pos] = digits[u%uint64(spec.radix)]
			u /= uint64(spec.radix)
		}
	}
	out := string(buf[pos:])
	if negative {
		return out, cell.ErrNone
	}
	if hasPlaces {
		if places < 0 || places > spec.chars {
			return "", cell.ErrNum
		}
		if places < len(out) {
			return "", cell.ErrNum
		}
		if places > len(out) {
			out = strings.Repeat("0", places-len(out)) + out
		}
	}
	return out, cell.ErrNone
}

func (vm *VM) basePlacesArg(args []Value, idx int) (int, bool, *cell.CellValue) {
	if len(args) <= idx || argMissing(args, idx) {
		return 0, false, nil
	}
	f, errv := vm.numOf(args[idx])
	if errv != nil {
		return 0, false, errv
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		e := cell.NewError(cell.ErrNum)
		return 0, false, &e
	}
	return int(math.Trunc(f)), true, nil
}

func baseToDec(vm *VM, args []Value, spec baseSpec) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	v, ok := parseSignedBase(s, spec)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(float64(v))
}

func decToBase(vm *VM, args []Value, spec baseSpec) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return cell.NewError(cell.ErrNum)
	}
	places, hasPlaces, errv := vm.basePlacesArg(args, 1)
	if errv != nil {
		return *errv
	}
	out, ec := formatSignedBase(int64(math.Trunc(f)), spec, places, hasPlaces)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return vm.strResult(out)
}

func baseToBase(vm *VM, args []Value, from, to baseSpec) cell.CellValue {
	s, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	v, ok := parseSignedBase(s, from)
	if !ok {
		return cell.NewError(cell.ErrNum)
	}
	places, hasPlaces, errv := vm.basePlacesArg(args, 1)
	if errv != nil {
		return *errv
	}
	out, ec := formatSignedBase(v, to, places, hasPlaces)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return vm.strResult(out)
}

func builtinBin2Dec(vm *VM, args []Value) cell.CellValue { return baseToDec(vm, args, binBase) }
func builtinBin2Hex(vm *VM, args []Value) cell.CellValue {
	return baseToBase(vm, args, binBase, hexBase)
}
func builtinBin2Oct(vm *VM, args []Value) cell.CellValue {
	return baseToBase(vm, args, binBase, octBase)
}
func builtinDec2Bin(vm *VM, args []Value) cell.CellValue { return decToBase(vm, args, binBase) }
func builtinDec2Hex(vm *VM, args []Value) cell.CellValue { return decToBase(vm, args, hexBase) }
func builtinDec2Oct(vm *VM, args []Value) cell.CellValue { return decToBase(vm, args, octBase) }
func builtinHex2Bin(vm *VM, args []Value) cell.CellValue {
	return baseToBase(vm, args, hexBase, binBase)
}
func builtinHex2Dec(vm *VM, args []Value) cell.CellValue { return baseToDec(vm, args, hexBase) }
func builtinHex2Oct(vm *VM, args []Value) cell.CellValue {
	return baseToBase(vm, args, hexBase, octBase)
}
func builtinOct2Bin(vm *VM, args []Value) cell.CellValue {
	return baseToBase(vm, args, octBase, binBase)
}
func builtinOct2Dec(vm *VM, args []Value) cell.CellValue { return baseToDec(vm, args, octBase) }
func builtinOct2Hex(vm *VM, args []Value) cell.CellValue {
	return baseToBase(vm, args, octBase, hexBase)
}

// ---------------------------------------------------------------------------
// Complex number functions
// ---------------------------------------------------------------------------

type excelComplex struct {
	re, im float64
	suffix string
}

const maxComplexTextLen = 1024

func parseComplexText(s string) (excelComplex, bool) {
	orig := strings.TrimSpace(s)
	if orig == "" || len(orig) > maxComplexTextLen {
		return excelComplex{}, false
	}
	lc := strings.ToLower(orig)
	if strings.Contains(lc, "nan") || strings.Contains(lc, "inf") {
		return excelComplex{}, false
	}
	suffix := ""
	work := orig
	last := work[len(work)-1]
	if last == 'i' || last == 'j' || last == 'I' || last == 'J' {
		suffix = strings.ToLower(string(last))
		work = strings.TrimSpace(work[:len(work)-1])
	}
	if suffix == "" {
		re, err := strconv.ParseFloat(work, 64)
		if err != nil || math.IsNaN(re) || math.IsInf(re, 0) {
			return excelComplex{}, false
		}
		return excelComplex{re: re, suffix: ""}, true
	}
	if work == "" {
		return excelComplex{im: 1, suffix: suffix}, true
	}
	if work == "+" {
		return excelComplex{im: 1, suffix: suffix}, true
	}
	if work == "-" {
		return excelComplex{im: -1, suffix: suffix}, true
	}
	split := -1
	for i := 1; i < len(work); i++ {
		if (work[i] == '+' || work[i] == '-') && work[i-1] != 'e' && work[i-1] != 'E' {
			split = i
		}
	}
	if split >= 0 {
		reStr := strings.TrimSpace(work[:split])
		imStr := strings.TrimSpace(work[split:])
		re, err := strconv.ParseFloat(reStr, 64)
		if err != nil || math.IsNaN(re) || math.IsInf(re, 0) {
			return excelComplex{}, false
		}
		var im float64
		switch imStr {
		case "+", "":
			im = 1
		case "-":
			im = -1
		default:
			im, err = strconv.ParseFloat(imStr, 64)
			if err != nil || math.IsNaN(im) || math.IsInf(im, 0) {
				return excelComplex{}, false
			}
		}
		return excelComplex{re: re, im: im, suffix: suffix}, true
	}
	im, err := strconv.ParseFloat(work, 64)
	if err != nil || math.IsNaN(im) || math.IsInf(im, 0) {
		return excelComplex{}, false
	}
	return excelComplex{im: im, suffix: suffix}, true
}

func formatComplexNumber(f float64) string {
	if f == 0 {
		f = 0
	}
	return strconv.FormatFloat(f, 'g', 15, 64)
}

func formatComplex(z excelComplex) string {
	if z.suffix == "" {
		z.suffix = "i"
	}
	if z.im == 0 {
		return formatComplexNumber(z.re)
	}
	imPart := func() string {
		abs := math.Abs(z.im)
		if abs == 1 {
			return z.suffix
		}
		return formatComplexNumber(abs) + z.suffix
	}
	if z.re == 0 {
		if z.im < 0 {
			return "-" + imPart()
		}
		return imPart()
	}
	if z.im < 0 {
		return formatComplexNumber(z.re) + "-" + imPart()
	}
	return formatComplexNumber(z.re) + "+" + imPart()
}

func (vm *VM) complexArgs(args []Value) ([]excelComplex, string, *cell.CellValue) {
	vals := make([]excelComplex, len(args))
	suffix := ""
	for i, arg := range args {
		s, errv := vm.textOf(arg)
		if errv != nil {
			return nil, "", errv
		}
		c, ok := parseComplexText(s)
		if !ok {
			e := cell.NewError(cell.ErrNum)
			return nil, "", &e
		}
		vals[i] = c
		if c.suffix == "j" {
			suffix = "j"
		}
	}
	if suffix == "" {
		suffix = "i"
	}
	return vals, suffix, nil
}

func builtinComplex(vm *VM, args []Value) cell.CellValue {
	re, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	im, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	suffix := "i"
	if len(args) >= 3 && !argMissing(args, 2) {
		s, errv := vm.textOf(args[2])
		if errv != nil {
			return *errv
		}
		if s != "i" && s != "j" {
			return cell.NewError(cell.ErrValue)
		}
		suffix = s
	}
	if math.IsNaN(re) || math.IsInf(re, 0) || math.IsNaN(im) || math.IsInf(im, 0) {
		return cell.NewError(cell.ErrNum)
	}
	if im == 0 {
		return vm.strResult(formatComplexNumber(re))
	}
	return vm.strResult(formatComplex(excelComplex{re: re, im: im, suffix: suffix}))
}

func complexUnary(args []Value, vm *VM, fn func(complex128) complex128) cell.CellValue {
	vals, suffix, errv := vm.complexArgs(args[:1])
	if errv != nil {
		return *errv
	}
	z := fn(complex(vals[0].re, vals[0].im))
	if math.IsNaN(real(z)) || math.IsNaN(imag(z)) || math.IsInf(real(z), 0) || math.IsInf(imag(z), 0) {
		return cell.NewError(cell.ErrNum)
	}
	return vm.strResult(formatComplex(excelComplex{re: real(z), im: imag(z), suffix: suffix}))
}

func builtinImReal(vm *VM, args []Value) cell.CellValue {
	vals, _, errv := vm.complexArgs(args[:1])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(vals[0].re)
}

func builtinImaginary(vm *VM, args []Value) cell.CellValue {
	vals, _, errv := vm.complexArgs(args[:1])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(vals[0].im)
}

func builtinImAbs(vm *VM, args []Value) cell.CellValue {
	vals, _, errv := vm.complexArgs(args[:1])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Hypot(vals[0].re, vals[0].im))
}

func builtinImArgument(vm *VM, args []Value) cell.CellValue {
	vals, _, errv := vm.complexArgs(args[:1])
	if errv != nil {
		return *errv
	}
	if vals[0].re == 0 && vals[0].im == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(math.Atan2(vals[0].im, vals[0].re))
}

func builtinImConjugate(vm *VM, args []Value) cell.CellValue {
	vals, suffix, errv := vm.complexArgs(args[:1])
	if errv != nil {
		return *errv
	}
	return vm.strResult(formatComplex(excelComplex{re: vals[0].re, im: -vals[0].im, suffix: suffix}))
}

func builtinImSum(vm *VM, args []Value) cell.CellValue {
	vals, suffix, errv := vm.complexArgs(args)
	if errv != nil {
		return *errv
	}
	var re, im float64
	for _, c := range vals {
		re += c.re
		im += c.im
	}
	return vm.strResult(formatComplex(excelComplex{re: re, im: im, suffix: suffix}))
}

func builtinImSub(vm *VM, args []Value) cell.CellValue {
	vals, suffix, errv := vm.complexArgs(args)
	if errv != nil {
		return *errv
	}
	return vm.strResult(formatComplex(excelComplex{re: vals[0].re - vals[1].re, im: vals[0].im - vals[1].im, suffix: suffix}))
}

func builtinImProduct(vm *VM, args []Value) cell.CellValue {
	vals, suffix, errv := vm.complexArgs(args)
	if errv != nil {
		return *errv
	}
	prod := complex(1, 0)
	for _, c := range vals {
		prod *= complex(c.re, c.im)
	}
	return vm.strResult(formatComplex(excelComplex{re: real(prod), im: imag(prod), suffix: suffix}))
}

func builtinImDiv(vm *VM, args []Value) cell.CellValue {
	vals, suffix, errv := vm.complexArgs(args)
	if errv != nil {
		return *errv
	}
	div := complex(vals[1].re, vals[1].im)
	if div == 0 {
		return cell.NewError(cell.ErrNum)
	}
	z := complex(vals[0].re, vals[0].im) / div
	return vm.strResult(formatComplex(excelComplex{re: real(z), im: imag(z), suffix: suffix}))
}

func builtinImExp(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Exp)
}

func builtinImLn(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Log)
}

func builtinImLog10(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, func(z complex128) complex128 { return cmplx.Log(z) / math.Ln10 })
}

func builtinImLog2(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, func(z complex128) complex128 { return cmplx.Log(z) / math.Ln2 })
}

func builtinImSqrt(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Sqrt)
}

func builtinImCos(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Cos)
}

func builtinImSin(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Sin)
}

func builtinImTan(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Tan)
}

func builtinImCosh(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Cosh)
}

func builtinImSinh(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Sinh)
}

func builtinImTanh(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, cmplx.Tanh)
}

func builtinImCot(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, func(z complex128) complex128 { return 1 / cmplx.Tan(z) })
}

func builtinImSec(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, func(z complex128) complex128 { return 1 / cmplx.Cos(z) })
}

func builtinImCsc(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, func(z complex128) complex128 { return 1 / cmplx.Sin(z) })
}

func builtinImSech(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, func(z complex128) complex128 { return 1 / cmplx.Cosh(z) })
}

func builtinImCsch(vm *VM, args []Value) cell.CellValue {
	return complexUnary(args, vm, func(z complex128) complex128 { return 1 / cmplx.Sinh(z) })
}

func builtinImPower(vm *VM, args []Value) cell.CellValue {
	vals, suffix, errv := vm.complexArgs(args[:1])
	if errv != nil {
		return *errv
	}
	p, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	z := cmplx.Pow(complex(vals[0].re, vals[0].im), complex(p, 0))
	if math.IsNaN(real(z)) || math.IsNaN(imag(z)) || math.IsInf(real(z), 0) || math.IsInf(imag(z), 0) {
		return cell.NewError(cell.ErrNum)
	}
	return vm.strResult(formatComplex(excelComplex{re: real(z), im: imag(z), suffix: suffix}))
}

// ---------------------------------------------------------------------------
// Bessel and related special functions
// ---------------------------------------------------------------------------

func digamma(x float64) float64 {
	res := 0.0
	for x < 8 {
		res -= 1 / x
		x++
	}
	inv := 1 / x
	inv2 := inv * inv
	res += math.Log(x) - 0.5*inv -
		inv2*(1.0/12-inv2*(1.0/120-inv2*(1.0/252-inv2*(1.0/240-inv2*(1.0/132)))))
	return res
}

func besselJSeries(n int, x float64) float64 {
	half := x / 2
	term := math.Pow(half, float64(n))
	for i := 1; i <= n; i++ {
		term /= float64(i)
	}
	sum := term
	for k := 1; k < 2000; k++ {
		term *= -(half * half) / (float64(k) * float64(n+k))
		sum += term
		if math.Abs(term) <= 1e-17*math.Abs(sum) {
			break
		}
	}
	return sum
}

func besselFiniteSum(n int, half float64) float64 {
	if n <= 0 {
		return 0
	}
	t := math.Pow(half, float64(-n))
	for i := 1; i <= n-1; i++ {
		t *= float64(i)
	}
	sum := 0.0
	for k := 0; k < n; k++ {
		if k%2 == 1 {
			sum -= t
		} else {
			sum += t
		}
		if k+1 < n {
			t *= half * half / (float64(n-k-1) * float64(k+1))
		}
	}
	return sum
}

func besselYSeries(n int, x float64) float64 {
	half := x / 2
	finite := besselFiniteSum(n, half)
	j := besselJSeries(n, x)
	// Infinite series.
	u := math.Pow(half, float64(n))
	for i := 1; i <= n; i++ {
		u /= float64(i)
	}
	u *= digamma(1) + digamma(float64(n+1))
	infSum := u
	for k := 1; k < 2000; k++ {
		ratio := (digamma(float64(k+1)) + digamma(float64(n+k+1))) /
			(digamma(float64(k)) + digamma(float64(n+k)))
		u *= ratio * (half * half) / (float64(k) * float64(n+k))
		if k%2 == 1 {
			infSum -= u
		} else {
			infSum += u
		}
		if math.Abs(u) <= 1e-17*math.Abs(infSum) {
			break
		}
	}
	return -(1/math.Pi)*finite + (2/math.Pi)*math.Log(half)*j - (1/math.Pi)*infSum
}

func besselISeries(n int, x float64) float64 {
	half := x / 2
	term := math.Pow(math.Abs(half), float64(n))
	for i := 1; i <= n; i++ {
		term /= float64(i)
	}
	sum := term
	for k := 1; k < 2000; k++ {
		term *= (half * half) / (float64(k) * float64(n+k))
		sum += term
		if math.Abs(term) <= 1e-17*math.Abs(sum) {
			break
		}
	}
	if half < 0 && n%2 == 1 {
		sum = -sum
	}
	return sum
}

func besselKSeries(n int, x float64) float64 {
	half := x / 2
	finite := besselFiniteSum(n, half)
	in := besselISeries(n, x)
	u := math.Pow(half, float64(n))
	for i := 1; i <= n; i++ {
		u /= float64(i)
	}
	u *= digamma(1) + digamma(float64(n+1))
	infSum := u
	for k := 1; k < 2000; k++ {
		ratio := (digamma(float64(k+1)) + digamma(float64(n+k+1))) /
			(digamma(float64(k)) + digamma(float64(n+k)))
		u *= ratio * (half * half) / (float64(k) * float64(n+k))
		infSum += u
		if math.Abs(u) <= 1e-17*math.Abs(infSum) {
			break
		}
	}
	signLog := 1.0
	if n%2 == 0 {
		signLog = -1
	}
	signSum := 1.0
	if n%2 == 1 {
		signSum = -1
	}
	return 0.5*finite + signLog*math.Log(half)*in + 0.5*signSum*infSum
}

func besselAsymptotic(n int, x float64, kind string) float64 {
	mu := 4.0 * float64(n*n)
	ax := math.Abs(x)
	// Standard alternating asymptotic series for P and Q.
	p := 1.0
	q := 0.0
	num := 1.0
	fact := 1.0
	for k := 1; k <= 6; k++ {
		odd := float64(2*k - 1)
		num *= (mu - odd*odd)
		fact *= float64(k)
		c := num / (fact * math.Pow(8*ax, float64(k)))
		if k%2 == 0 {
			if (k/2)%2 == 1 {
				p -= c
			} else {
				p += c
			}
		} else {
			if ((k-1)/2)%2 == 0 {
				q += c
			} else {
				q -= c
			}
		}
	}
	chi := ax - float64(n)*math.Pi/2 - math.Pi/4
	if kind == "J" || kind == "Y" {
		scale := math.Sqrt(2 / (math.Pi * ax))
		if kind == "J" {
			return scale * (math.Cos(chi)*p - math.Sin(chi)*q)
		}
		return scale * (math.Sin(chi)*p + math.Cos(chi)*q)
	}
	all, alt := 1.0, 1.0
	num = 1.0
	fact = 1.0
	for k := 1; k <= 8; k++ {
		odd := float64(2*k - 1)
		num *= (mu - odd*odd)
		fact *= float64(k)
		c := num / (fact * math.Pow(8*ax, float64(k)))
		all += c
		if k%2 == 1 {
			alt -= c
		} else {
			alt += c
		}
	}
	if kind == "I" {
		return math.Exp(ax) / math.Sqrt(2*math.Pi*ax) * alt
	}
	return math.Sqrt(math.Pi/(2*ax)) * math.Exp(-ax) * all
}

func (vm *VM) besselArgs(args []Value) (x float64, n int, errv *cell.CellValue) {
	x, errv = vm.numOf(args[0])
	if errv != nil {
		return
	}
	n, errv = vm.intArg(args[1])
	if errv != nil {
		return
	}
	if n < 0 {
		e := cell.NewError(cell.ErrNum)
		errv = &e
	}
	return
}

func builtinBesselJ(vm *VM, args []Value) cell.CellValue {
	x, n, errv := vm.besselArgs(args)
	if errv != nil {
		return *errv
	}
	ax := math.Abs(x)
	var out float64
	if ax >= 30 {
		out = besselAsymptotic(n, ax, "J")
	} else {
		out = besselJSeries(n, ax)
	}
	if x < 0 && n%2 == 1 {
		out = -out
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinBesselI(vm *VM, args []Value) cell.CellValue {
	x, n, errv := vm.besselArgs(args)
	if errv != nil {
		return *errv
	}
	ax := math.Abs(x)
	var out float64
	if ax >= 30 {
		out = besselAsymptotic(n, ax, "I")
	} else {
		out = besselISeries(n, ax)
	}
	if x < 0 && n%2 == 1 {
		out = -out
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinBesselY(vm *VM, args []Value) cell.CellValue {
	x, n, errv := vm.besselArgs(args)
	if errv != nil {
		return *errv
	}
	if x <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	var out float64
	if x >= 30 {
		out = besselAsymptotic(n, x, "Y")
	} else {
		out = besselYSeries(n, x)
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinBesselK(vm *VM, args []Value) cell.CellValue {
	x, n, errv := vm.besselArgs(args)
	if errv != nil {
		return *errv
	}
	if x <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	var out float64
	if x >= 30 {
		out = besselAsymptotic(n, x, "K")
	} else {
		out = besselKSeries(n, x)
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinErf(vm *VM, args []Value) cell.CellValue {
	lower, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if len(args) < 2 || argMissing(args, 1) {
		return cell.NewNumber(math.Erf(lower))
	}
	upper, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Erf(upper) - math.Erf(lower))
}

func builtinErfPrecise(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Erf(x))
}

func builtinErfc(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Erfc(x))
}

func builtinDelta(vm *VM, args []Value) cell.CellValue {
	a, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	b := 0.0
	if len(args) >= 2 && !argMissing(args, 1) {
		b, errv = vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
	}
	if a == b {
		return cell.NewNumber(1)
	}
	return cell.NewNumber(0)
}

func builtinGeStep(vm *VM, args []Value) cell.CellValue {
	a, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	step := 0.0
	if len(args) >= 2 && !argMissing(args, 1) {
		step, errv = vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
	}
	if a >= step {
		return cell.NewNumber(1)
	}
	return cell.NewNumber(0)
}

// ---------------------------------------------------------------------------
// CONVERT
// ---------------------------------------------------------------------------

type unitDef struct {
	category string
	factor   float64 // multiplier to category base unit
	metric   bool    // accepts SI prefixes
}

var convertUnits = map[string]unitDef{
	// Mass (base kg).
	"g":        {"mass", 0.001, true},
	"sg":       {"mass", 14.5939029372, false},
	"lbm":      {"mass", 0.45359237, false},
	"u":        {"mass", 1.66053906660e-27, false},
	"ozm":      {"mass", 0.028349523125, false},
	"grain":    {"mass", 6.479891e-5, false},
	"cwt":      {"mass", 45.359237, false},
	"shweight": {"mass", 45.359237, false},
	"uk_cwt":   {"mass", 50.80234544, false},
	"lcwt":     {"mass", 50.80234544, false},
	"hweight":  {"mass", 50.80234544, false},
	"stone":    {"mass", 6.35029318, false},
	"ton":      {"mass", 907.18474, false},
	"uk_ton":   {"mass", 1016.0469088, false},
	"LTON":     {"mass", 1016.0469088, false},
	"brton":    {"mass", 1016.0469088, false},

	// Distance (base m).
	"m":         {"dist", 1, true},
	"mi":        {"dist", 1609.344, false},
	"Nmi":       {"dist", 1852, false},
	"in":        {"dist", 0.0254, false},
	"ft":        {"dist", 0.3048, false},
	"yd":        {"dist", 0.9144, false},
	"ang":       {"dist", 1e-10, false},
	"ell":       {"dist", 1.143, false},
	"ly":        {"dist", 9.4607304725808e15, false},
	"parsec":    {"dist", 3.0856775814913673e16, false},
	"pc":        {"dist", 3.0856775814913673e16, false},
	"Pica":      {"dist", 0.004233333333333333, false},
	"Picapt":    {"dist", 0.0003527777777777778, false},
	"pica":      {"dist", 0.004233333333333333, false},
	"point":     {"dist", 0.0003527777777777778, false},
	"survey_mi": {"dist", 1609.3472186944375, false},

	// Time (base s).
	"yr":  {"time", 31557600, false},
	"day": {"time", 86400, false},
	"d":   {"time", 86400, false},
	"hr":  {"time", 3600, false},
	"mn":  {"time", 60, false},
	"min": {"time", 60, false},
	"sec": {"time", 1, false},
	"s":   {"time", 1, true},

	// Pressure (base Pa).
	"Pa":   {"pressure", 1, true},
	"p":    {"pressure", 1, false},
	"atm":  {"pressure", 101325, false},
	"at":   {"pressure", 98066.5, false},
	"mmHg": {"pressure", 133.322387415, false},
	"Torr": {"pressure", 133.32236842105263, false},
	"psi":  {"pressure", 6894.757293168361, false},

	// Force (base N).
	"N":    {"force", 1, true},
	"dyn":  {"force", 1e-5, false},
	"dy":   {"force", 1e-5, false},
	"lbf":  {"force", 4.4482216152605, false},
	"pond": {"force", 0.00980665, false},

	// Energy (base J).
	"J":   {"energy", 1, true},
	"e":   {"energy", 1e-7, false},
	"c":   {"energy", 4.184, false},
	"cal": {"energy", 4.1868, false},
	"eV":  {"energy", 1.602176634e-19, false},
	"ev":  {"energy", 1.602176634e-19, false},
	"HPh": {"energy", 2684519.5376961727, false},
	"hh":  {"energy", 2684519.5376961727, false},
	"Wh":  {"energy", 3600, false},
	"wh":  {"energy", 3600, false},
	"flb": {"energy", 1.3558179483314004, false},
	"BTU": {"energy", 1055.05585262, false},
	"btu": {"energy", 1055.05585262, false},

	// Power (base W).
	"W":  {"power", 1, true},
	"w":  {"power", 1, false},
	"HP": {"power", 745.6998715822702, false},
	"h":  {"power", 745.6998715822702, false},
	"PS": {"power", 735.49875, false},

	// Magnetism (base T).
	"T":  {"mag", 1, true},
	"ga": {"mag", 1e-4, false},
	"G":  {"mag", 1e-4, false},

	// Volume (base L).
	"tsp":    {"volume", 0.00492892159375, false},
	"tbs":    {"volume", 0.01478676478125, false},
	"oz":     {"volume", 0.0295735295625, false},
	"cup":    {"volume", 0.2365882365, false},
	"pt":     {"volume", 0.473176473, false},
	"us_pt":  {"volume", 0.473176473, false},
	"uk_pt":  {"volume", 0.56826125, false},
	"qt":     {"volume", 0.946352946, false},
	"uk_qt":  {"volume", 1.1365225, false},
	"gal":    {"volume", 3.785411784, false},
	"uk_gal": {"volume", 4.54609, false},
	"barrel": {"volume", 158.987294928, false},
	"bushel": {"volume", 35.23907016688, false},
	"l":      {"volume", 1, true},
	"L":      {"volume", 1, true},
	"lt":     {"volume", 1, true},
	"m3":     {"volume", 1000, true},
	"in3":    {"volume", 0.016387064, false},
	"ft3":    {"volume", 28.316846592, false},
	"yd3":    {"volume", 764.554857984, false},

	// Area (base m2).
	"m2":      {"area", 1, true},
	"mi2":     {"area", 1609.344 * 1609.344, false},
	"Nmi2":    {"area", 1852 * 1852, false},
	"in2":     {"area", 0.00064516, false},
	"ft2":     {"area", 0.09290304, false},
	"yd2":     {"area", 0.83612736, false},
	"ang2":    {"area", 1e-20, false},
	"ly2":     {"area", 9.4607304725808e15 * 9.4607304725808e15, false},
	"ar":      {"area", 100, false},
	"arer":    {"area", 100, false},
	"ha":      {"area", 10000, false},
	"acre":    {"area", 4046.8564224, false},
	"us_acre": {"area", 4046.8564224, false},
	"uk_acre": {"area", 4046.8564224, false},
	"morgen":  {"area", 2500, false},

	// Speed (base m/s).
	"m/s":   {"speed", 1, false},
	"m/sec": {"speed", 1, false},
	"m/h":   {"speed", 1.0 / 3600.0, false},
	"m/hr":  {"speed", 1.0 / 3600.0, false},
	"mph":   {"speed", 1609.344 / 3600.0, false},
	"kn":    {"speed", 1852.0 / 3600.0, false},
	"admkn": {"speed", 1853.184 / 3600.0, false},

	// Information (base bit).
	"bit":  {"info", 1, false},
	"byte": {"info", 8, false},
	"kb":   {"info", 1e3, false},
	"kB":   {"info", 8e3, false},
	"Mb":   {"info", 1e6, false},
	"MB":   {"info", 8e6, false},
	"Gb":   {"info", 1e9, false},
	"GB":   {"info", 8e9, false},
	"Tb":   {"info", 1e12, false},
	"TB":   {"info", 8e12, false},
	"Pb":   {"info", 1e15, false},
	"PB":   {"info", 8e15, false},
	"Eb":   {"info", 1e18, false},
	"EB":   {"info", 8e18, false},
	"Zb":   {"info", 1e21, false},
	"ZB":   {"info", 8e21, false},
	"Yb":   {"info", 1e24, false},
	"YB":   {"info", 8e24, false},
	"Kib":  {"info", 1024, false},
	"KiB":  {"info", 8 * 1024, false},
	"Mib":  {"info", 1024 * 1024, false},
	"MiB":  {"info", 8 * 1024 * 1024, false},
	"Gib":  {"info", 1024 * 1024 * 1024, false},
	"GiB":  {"info", 8 * 1024 * 1024 * 1024, false},
	"Tib":  {"info", 1024 * 1024 * 1024 * 1024, false},
	"TiB":  {"info", 8 * 1024 * 1024 * 1024 * 1024, false},
	"Pib":  {"info", 1024 * 1024 * 1024 * 1024 * 1024, false},
	"PiB":  {"info", 8 * 1024 * 1024 * 1024 * 1024 * 1024, false},
	"Eib":  {"info", 1024 * 1024 * 1024 * 1024 * 1024 * 1024, false},
	"EiB":  {"info", 8 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024, false},
	"Zib":  {"info", 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024, false},
	"ZiB":  {"info", 8 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024, false},
	"Yib":  {"info", 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024, false},
	"YiB":  {"info", 8 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024, false},
}

// prefixTable holds SI prefixes accepted by CONVERT for metric units.
var convertPrefixes = []struct {
	symbol string
	mult   float64
}{
	{"Y", 1e24}, {"Z", 1e21}, {"E", 1e18}, {"P", 1e15}, {"T", 1e12},
	{"G", 1e9}, {"M", 1e6}, {"k", 1e3}, {"h", 1e2}, {"e", 1e1},
	{"d", 1e-1}, {"c", 1e-2}, {"m", 1e-3}, {"u", 1e-6}, {"n", 1e-9},
	{"p", 1e-12}, {"f", 1e-15}, {"a", 1e-18}, {"z", 1e-21}, {"y", 1e-24},
}

func lookupConvertUnit(name string) (unitDef, bool) {
	if u, ok := convertUnits[name]; ok {
		return u, true
	}
	for _, p := range convertPrefixes {
		if strings.HasPrefix(name, p.symbol) && len(name) > len(p.symbol) {
			base := name[len(p.symbol):]
			if u, ok := convertUnits[base]; ok && u.metric {
				return unitDef{category: u.category, factor: u.factor * p.mult, metric: false}, true
			}
		}
	}
	return unitDef{}, false
}

func convertTemperature(x float64, from, to string) (float64, bool) {
	toC := func(v float64, unit string) (float64, bool) {
		switch unit {
		case "C", "cel":
			return v, true
		case "F", "fah":
			return (v - 32) * 5 / 9, true
		case "K", "kel":
			return v - 273.15, true
		case "Rank":
			return (v - 491.67) * 5 / 9, true
		case "Reau":
			return v * 1.25, true
		}
		return 0, false
	}
	fromC := func(v float64, unit string) (float64, bool) {
		switch unit {
		case "C", "cel":
			return v, true
		case "F", "fah":
			return v*9/5 + 32, true
		case "K", "kel":
			return v + 273.15, true
		case "Rank":
			return v*9/5 + 491.67, true
		case "Reau":
			return v / 1.25, true
		}
		return 0, false
	}
	c, ok := toC(x, from)
	if !ok {
		return 0, false
	}
	return fromC(c, to)
}

func builtinConvert(vm *VM, args []Value) cell.CellValue {
	num, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	from, errv := vm.textOf(args[1])
	if errv != nil {
		return *errv
	}
	to, errv := vm.textOf(args[2])
	if errv != nil {
		return *errv
	}
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	tempUnits := map[string]bool{"C": true, "cel": true, "F": true, "fah": true, "K": true, "kel": true, "Rank": true, "Reau": true}
	if tempUnits[from] || tempUnits[to] {
		if !tempUnits[from] || !tempUnits[to] {
			return cell.NewError(cell.ErrNA)
		}
		out, ok := convertTemperature(num, from, to)
		if !ok {
			return cell.NewError(cell.ErrNA)
		}
		return cell.NewNumber(out)
	}
	fu, okFrom := lookupConvertUnit(from)
	tu, okTo := lookupConvertUnit(to)
	if !okFrom || !okTo || fu.category != tu.category {
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewNumber(num * fu.factor / tu.factor)
}
