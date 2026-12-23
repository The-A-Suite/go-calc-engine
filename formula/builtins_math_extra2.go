package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/internal/xnum"
)

// ---------------------------------------------------------------------------
// Sum-of-powers and series helpers
// ---------------------------------------------------------------------------

func builtinSumSq(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	sum := 0.0
	for _, x := range nums {
		sum += x * x
	}
	return cell.NewNumber(sum)
}

// pairedArrayNumbers aligns two array/reference operands, ignoring pairs where
// either side is non-numeric and propagating cell errors.
func (vm *VM) pairedArrayNumbers(a, b Value) (xs, ys []float64, errp *cell.CellValue) {
	ra, ca, va := vm.rectCells(a)
	rb, cb, vb := vm.rectCells(b)
	if ra != rb || ca != cb {
		e := cell.NewError(cell.ErrNA)
		return nil, nil, &e
	}
	for i := range va {
		if va[i].Type == cell.TypeError {
			e := va[i]
			return nil, nil, &e
		}
		if vb[i].Type == cell.TypeError {
			e := vb[i]
			return nil, nil, &e
		}
		if va[i].Type != cell.TypeNumber || vb[i].Type != cell.TypeNumber {
			continue
		}
		xs = append(xs, va[i].Num)
		ys = append(ys, vb[i].Num)
	}
	return xs, ys, nil
}

func sumX2(vm *VM, args []Value, mode int) cell.CellValue {
	xs, ys, errp := vm.pairedArrayNumbers(args[0], args[1])
	if errp != nil {
		return *errp
	}
	sum := 0.0
	for i := range xs {
		switch mode {
		case 0: // SUMX2MY2
			sum += xs[i]*xs[i] - ys[i]*ys[i]
		case 1: // SUMX2PY2
			sum += xs[i]*xs[i] + ys[i]*ys[i]
		default: // SUMXMY2
			d := xs[i] - ys[i]
			sum += d * d
		}
	}
	return cell.NewNumber(sum)
}

func builtinSumX2MY2(vm *VM, args []Value) cell.CellValue { return sumX2(vm, args, 0) }
func builtinSumX2PY2(vm *VM, args []Value) cell.CellValue { return sumX2(vm, args, 1) }
func builtinSumXMY2(vm *VM, args []Value) cell.CellValue  { return sumX2(vm, args, 2) }

func builtinSeriesSum(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	n, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	m, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	coeffs, errv := flattenedNumbers(vm, args[3])
	if errv != nil {
		return *errv
	}
	sum := 0.0
	for i, c := range coeffs {
		sum += c * math.Pow(x, n+float64(i)*m)
	}
	return cell.NewNumber(sum)
}

func builtinSqrtPi(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x < 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Sqrt(x * math.Pi))
}

func builtinMultinomial(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	total := 0.0
	lgSum := 0.0
	for _, x := range nums {
		if x < 0 {
			return cell.NewError(cell.ErrNum)
		}
		v := math.Trunc(x)
		total += v
		lg, _ := math.Lgamma(v + 1)
		lgSum += lg
	}
	lt, _ := math.Lgamma(total + 1)
	out := math.Exp(lt - lgSum)
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func logComb(n, k float64) float64 {
	ln, _ := math.Lgamma(n + 1)
	lk, _ := math.Lgamma(k + 1)
	lnk, _ := math.Lgamma(n - k + 1)
	return ln - lk - lnk
}

func builtinCombina(vm *VM, args []Value) cell.CellValue {
	nRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	kRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := math.Trunc(nRaw)
	k := math.Trunc(kRaw)
	if n < 0 || k < 0 || n == 0 {
		if n == 0 && k == 0 {
			return cell.NewNumber(1)
		}
		return cell.NewError(cell.ErrNum)
	}
	out := math.Exp(logComb(n+k-1, k))
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinPermutationA(vm *VM, args []Value) cell.CellValue {
	nRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	kRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	n := math.Trunc(nRaw)
	k := math.Trunc(kRaw)
	if n < 0 || k < 0 || (n == 0 && k == 0) {
		if n == 0 && k == 0 {
			return cell.NewNumber(1)
		}
		return cell.NewError(cell.ErrNum)
	}
	out := math.Pow(n, k)
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

// ---------------------------------------------------------------------------
// Precision rounding and reciprocal/inverse trigonometry
// ---------------------------------------------------------------------------

func builtinIsoCeiling(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	sig := 1.0
	if len(args) >= 2 && !argMissing(args, 1) {
		s, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		sig = math.Abs(s)
	}
	if sig == 0 {
		return cell.NewNumber(0)
	}
	return cell.NewNumber(math.Ceil(xnum.Snap(x/sig)) * sig)
}

func builtinFloorPrecise(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	sig := 1.0
	if len(args) >= 2 && !argMissing(args, 1) {
		s, errv := vm.numOf(args[1])
		if errv != nil {
			return *errv
		}
		sig = math.Abs(s)
	}
	if sig == 0 {
		return cell.NewNumber(0)
	}
	return cell.NewNumber(math.Floor(xnum.Snap(x/sig)) * sig)
}

func builtinAcosh(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Acosh(x))
}

func builtinAsinh(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Asinh(x))
}

func builtinAtanh(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x <= -1 || x >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Atanh(x))
}

func builtinAcot(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x == 0 {
		return cell.NewNumber(math.Pi / 2)
	}
	if x < 0 {
		return cell.NewNumber(math.Pi + math.Atan(1/x))
	}
	return cell.NewNumber(math.Atan(1 / x))
}

func builtinAcoth(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x >= -1 && x <= 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(0.5 * math.Log((x+1)/(x-1)))
}

func builtinAsec(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x > -1 && x < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Acos(1 / x))
}

func builtinAsech(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x <= 0 || x > 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(math.Acosh(1 / x))
}

func builtinCot(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	s := math.Sin(x)
	if s == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(math.Cos(x) / s)
}

func builtinCoth(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	t := math.Tanh(x)
	if t == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(1 / t)
}

func builtinSec(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	c := math.Cos(x)
	if c == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(1 / c)
}

func builtinSech(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(1 / math.Cosh(x))
}

func builtinCsc(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	s := math.Sin(x)
	if s == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(1 / s)
}

func builtinCsch(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	s := math.Sinh(x)
	if s == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(1 / s)
}

// ---------------------------------------------------------------------------
// Matrix functions
// ---------------------------------------------------------------------------

func (vm *VM) numericMatrix(v Value) (int, []float64, *cell.CellValue) {
	rows, cols, vals := vm.rectCells(v)
	if rows != cols || rows == 0 {
		e := cell.NewError(cell.ErrValue)
		return 0, nil, &e
	}
	data := make([]float64, len(vals))
	for i, cv := range vals {
		if cv.Type == cell.TypeError {
			e := cv
			return 0, nil, &e
		}
		if cv.Type == cell.TypeEmpty {
			data[i] = 0
			continue
		}
		f, ec := cell.ToNumber(cv, vm.resolve)
		if ec != cell.ErrNone {
			e := cell.NewError(cell.ErrValue)
			return 0, nil, &e
		}
		data[i] = f
	}
	return rows, data, nil
}

func builtinMDeterm(vm *VM, args []Value) cell.CellValue {
	n, data, errv := vm.numericMatrix(args[0])
	if errv != nil {
		return *errv
	}
	a := append([]float64(nil), data...)
	det := 1.0
	for col := 0; col < n; col++ {
		pivot := col
		maxAbs := math.Abs(a[col*n+col])
		for r := col + 1; r < n; r++ {
			if v := math.Abs(a[r*n+col]); v > maxAbs {
				maxAbs = v
				pivot = r
			}
		}
		if maxAbs == 0 {
			return cell.NewNumber(0)
		}
		if pivot != col {
			for c := col; c < n; c++ {
				a[col*n+c], a[pivot*n+c] = a[pivot*n+c], a[col*n+c]
			}
			det = -det
		}
		p := a[col*n+col]
		det *= p
		for r := col + 1; r < n; r++ {
			factor := a[r*n+col] / p
			for c := col; c < n; c++ {
				a[r*n+c] -= factor * a[col*n+c]
			}
		}
	}
	return cell.NewNumber(det)
}

func builtinMInverse(vm *VM, args []Value) cell.CellValue {
	n, data, errv := vm.numericMatrix(args[0])
	if errv != nil {
		return *errv
	}
	a := append([]float64(nil), data...)
	inv := make([]float64, n*n)
	for i := 0; i < n; i++ {
		inv[i*n+i] = 1
	}
	for col := 0; col < n; col++ {
		pivot := col
		maxAbs := math.Abs(a[col*n+col])
		for r := col + 1; r < n; r++ {
			if v := math.Abs(a[r*n+col]); v > maxAbs {
				maxAbs = v
				pivot = r
			}
		}
		if maxAbs == 0 {
			return cell.NewError(cell.ErrValue)
		}
		if pivot != col {
			for c := 0; c < n; c++ {
				a[col*n+c], a[pivot*n+c] = a[pivot*n+c], a[col*n+c]
				inv[col*n+c], inv[pivot*n+c] = inv[pivot*n+c], inv[col*n+c]
			}
		}
		p := a[col*n+col]
		for c := 0; c < n; c++ {
			a[col*n+c] /= p
			inv[col*n+c] /= p
		}
		for r := 0; r < n; r++ {
			if r == col {
				continue
			}
			factor := a[r*n+col]
			if factor == 0 {
				continue
			}
			for c := 0; c < n; c++ {
				a[r*n+c] -= factor * a[col*n+c]
				inv[r*n+c] -= factor * inv[col*n+c]
			}
		}
	}
	out := make([]cell.CellValue, n*n)
	for i, f := range inv {
		out[i] = cell.NewNumber(f)
	}
	return vm.newArray(n, n, out)
}
