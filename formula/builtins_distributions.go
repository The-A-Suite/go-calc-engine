package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// Standard normal density and cumulative distribution.
func normalPDF(z float64) float64 {
	return math.Exp(-0.5*z*z) / math.Sqrt(2*math.Pi)
}

func normalCDF(z float64) float64 {
	return 0.5 * math.Erfc(-z/math.Sqrt2)
}

// normalInv returns the standard normal quantile for p in (0, 1) using
// Acklam's rational approximation followed by two Halley refinement steps.
func normalInv(p float64) float64 {
	const (
		a1 = -3.969683028665376e+01
		a2 = 2.209460984245205e+02
		a3 = -2.759285104469687e+02
		a4 = 1.383577518672690e+02
		a5 = -3.066479806614716e+01
		a6 = 2.506628277459239e+00

		b1 = -5.447609879822406e+01
		b2 = 1.615858368580409e+02
		b3 = -1.556989798598866e+02
		b4 = 6.680131188771972e+01
		b5 = -1.328068155288572e+01

		c1 = -7.784894002430293e-03
		c2 = -3.223964580411365e-01
		c3 = -2.400758277161838e+00
		c4 = -2.549732539343734e+00
		c5 = 4.374664141464968e+00
		c6 = 2.938163982698783e+00

		d1 = 7.784695709041462e-03
		d2 = 3.224671290700398e-01
		d3 = 2.445134137142996e+00
		d4 = 3.754408661907416e+00

		pLow  = 0.02425
		pHigh = 1 - pLow
	)

	var x float64
	switch {
	case p < pLow:
		q := math.Sqrt(-2 * math.Log(p))
		x = (((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) /
			((((d1*q+d2)*q+d3)*q+d4)*q + 1)
	case p <= pHigh:
		q := p - 0.5
		r := q * q
		x = (((((a1*r+a2)*r+a3)*r+a4)*r+a5)*r + a6) * q /
			(((((b1*r+b2)*r+b3)*r+b4)*r+b5)*r + 1)
	default:
		q := math.Sqrt(-2 * math.Log(1-p))
		x = -(((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) /
			((((d1*q+d2)*q+d3)*q+d4)*q + 1)
	}

	for i := 0; i < 2; i++ {
		e := normalCDF(x) - p
		u := e * math.Sqrt(2*math.Pi) * math.Exp(0.5*x*x)
		x -= u / (1 + 0.5*x*u)
	}
	return x
}

func logBeta(a, b float64) float64 {
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lab, _ := math.Lgamma(a + b)
	return la + lb - lab
}

// betaContinuedFraction evaluates the continued fraction for the incomplete
// beta function using the modified Lentz algorithm.
func betaContinuedFraction(a, b, x float64) float64 {
	const (
		maxIterations = 10000
		eps           = 3e-16
		fpMin         = 1e-300
	)
	qab := a + b
	qap := a + 1
	qam := a - 1
	c := 1.0
	d := 1 - qab*x/qap
	if math.Abs(d) < fpMin {
		d = fpMin
	}
	d = 1 / d
	h := d
	for m := 1; m <= maxIterations; m++ {
		mf := float64(m)
		m2 := 2 * mf
		aa := mf * (b - mf) * x / ((qam + m2) * (a + m2))
		d = 1 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1 / d
		h *= d * c

		aa = -(a + mf) * (qab + mf) * x / ((a + m2) * (qap + m2))
		d = 1 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1 / d
		delta := d * c
		h *= delta
		if math.Abs(delta-1) < eps {
			break
		}
	}
	return h
}

// regularizedBeta returns the regularized lower incomplete beta I_x(a, b).
func regularizedBeta(a, b, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	bt := math.Exp(a*math.Log(x) + b*math.Log1p(-x) - logBeta(a, b))
	if x < (a+1)/(a+b+2) {
		return bt * betaContinuedFraction(a, b, x) / a
	}
	return 1 - bt*betaContinuedFraction(b, a, 1-x)/b
}

// regularizedGammaP returns the regularized lower incomplete gamma P(a, x).
func regularizedGammaP(a, x float64) float64 {
	if x <= 0 {
		return 0
	}
	lg, _ := math.Lgamma(a)
	if x < a+1 {
		const (
			maxIterations = 10000
			eps           = 3e-16
		)
		ap := a
		sum := 1 / a
		delta := sum
		for n := 1; n <= maxIterations; n++ {
			ap++
			delta *= x / ap
			sum += delta
			if math.Abs(delta) < math.Abs(sum)*eps {
				break
			}
		}
		return sum * math.Exp(-x+a*math.Log(x)-lg)
	}
	const (
		maxIterations = 10000
		eps           = 3e-16
		fpMin         = 1e-300
	)
	b := x + 1 - a
	c := 1 / fpMin
	d := 1 / b
	h := d
	for i := 1; i <= maxIterations; i++ {
		fi := float64(i)
		an := -fi * (fi - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = b + an/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1 / d
		delta := d * c
		h *= delta
		if math.Abs(delta-1) < eps {
			break
		}
	}
	q := math.Exp(-x+a*math.Log(x)-lg) * h
	return 1 - q
}

// tDistributionPDF evaluates the Student's t density with integer df >= 1.
func tDistributionPDF(x, df float64) float64 {
	lg1, _ := math.Lgamma((df + 1) / 2)
	lg2, _ := math.Lgamma(df / 2)
	return math.Exp(lg1 - lg2 - 0.5*math.Log(df*math.Pi) - ((df+1)/2)*math.Log1p(x*x/df))
}

// tDistributionCDF evaluates the Student's t cumulative distribution for
// integer df >= 1.
func tDistributionCDF(x, df float64) float64 {
	if x == 0 {
		return 0.5
	}
	ratio := df / (df + x*x)
	ib := regularizedBeta(df/2, 0.5, ratio)
	if x < 0 {
		return 0.5 * ib
	}
	return 1 - 0.5*ib
}

func chiSquarePDF(x, df float64) float64 {
	a := df / 2
	lg, _ := math.Lgamma(a)
	return math.Exp((a-1)*math.Log(x) - x/2 - a*math.Log(2) - lg)
}

func fDistributionPDF(x, d1, d2 float64) float64 {
	return math.Exp(0.5*d1*math.Log(d1) + (0.5*d1-1)*math.Log(x) +
		0.5*d2*math.Log(d2) - 0.5*(d1+d2)*math.Log(d1*x+d2) -
		logBeta(d1/2, d2/2))
}

// boolOf coerces a logical argument, propagating errors.
func (vm *VM) boolOf(v Value) (bool, *cell.CellValue) {
	sv := vm.scalar(v)
	if sv.Type == cell.TypeError {
		return false, &sv
	}
	b, ec := cell.ToBool(sv, vm.resolve)
	if ec != cell.ErrNone {
		e := cell.NewError(ec)
		return false, &e
	}
	return b, nil
}

func builtinNormDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	mean, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	sd, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[3])
	if errb != nil {
		return *errb
	}
	if sd <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	z := (x - mean) / sd
	if cumulative {
		return cell.NewNumber(normalCDF(z))
	}
	return cell.NewNumber(normalPDF(z) / sd)
}

func builtinNormInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	mean, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	sd, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if p <= 0 || p >= 1 || sd <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(mean + sd*normalInv(p))
}

func builtinNormSDist(vm *VM, args []Value) cell.CellValue {
	z, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[1])
	if errb != nil {
		return *errb
	}
	if cumulative {
		return cell.NewNumber(normalCDF(z))
	}
	return cell.NewNumber(normalPDF(z))
}

func builtinNormSInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if p <= 0 || p >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(normalInv(p))
}

func builtinTDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[2])
	if errb != nil {
		return *errb
	}
	df := math.Trunc(dfRaw)
	if df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	if cumulative {
		return cell.NewNumber(tDistributionCDF(x, df))
	}
	return cell.NewNumber(tDistributionPDF(x, df))
}

func builtinTInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	df := math.Trunc(dfRaw)
	if p <= 0 || p >= 1 || df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	if p == 0.5 {
		return cell.NewNumber(0)
	}
	if p < 0.5 {
		return cell.NewNumber(-tQuantile(1-p, df))
	}
	return cell.NewNumber(tQuantile(p, df))
}

// tQuantile inverts tDistributionCDF for p in (0.5, 1) via bracketing and
// bisection.
func tQuantile(p, df float64) float64 {
	lo, hi := 0.0, 1.0
	for tDistributionCDF(hi, df) < p && hi < 1e300 {
		hi *= 2
	}
	for i := 0; i < 200; i++ {
		mid := lo + (hi-lo)/2
		if mid == lo || mid == hi {
			break
		}
		if tDistributionCDF(mid, df) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo + (hi-lo)/2
}

func builtinChiSqDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[2])
	if errb != nil {
		return *errb
	}
	df := math.Trunc(dfRaw)
	if x < 0 || df < 1 || df > 1e10 {
		return cell.NewError(cell.ErrNum)
	}
	if cumulative {
		return cell.NewNumber(regularizedGammaP(df/2, x/2))
	}
	if x == 0 {
		switch df {
		case 1:
			return cell.NewError(cell.ErrNum)
		case 2:
			return cell.NewNumber(0.5)
		default:
			return cell.NewNumber(0)
		}
	}
	return cell.NewNumber(chiSquarePDF(x, df))
}

func builtinFDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	d1Raw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	d2Raw, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[3])
	if errb != nil {
		return *errb
	}
	d1, d2 := math.Trunc(d1Raw), math.Trunc(d2Raw)
	if x < 0 || d1 < 1 || d2 < 1 {
		return cell.NewError(cell.ErrNum)
	}
	if cumulative {
		if x == 0 {
			return cell.NewNumber(0)
		}
		denom := d1*x + d2
		if math.IsInf(denom, 0) {
			return cell.NewNumber(1)
		}
		return cell.NewNumber(regularizedBeta(d1/2, d2/2, d1*x/denom))
	}
	if x == 0 {
		switch d1 {
		case 1:
			return cell.NewError(cell.ErrNum)
		case 2:
			return cell.NewNumber(1)
		default:
			return cell.NewNumber(0)
		}
	}
	return cell.NewNumber(fDistributionPDF(x, d1, d2))
}
