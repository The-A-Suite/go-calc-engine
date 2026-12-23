package formula

import (
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// maxDistIterations bounds the remaining direct-sum distribution paths so
// pathological parameter combinations fail fast with #NUM! instead of
// occupying the engine for an unbounded amount of time.
const maxDistIterations = 1_000_000

func finiteNum(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func invertCDF(f func(float64) float64, target, lo, hi float64) (float64, bool) {
	for i := 0; i < 200; i++ {
		mid := lo + (hi-lo)/2
		if mid == lo || mid == hi {
			break
		}
		if f(mid) < target {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo + (hi-lo)/2, true
}

// ---------------------------------------------------------------------------
// Beta distribution
// ---------------------------------------------------------------------------

func builtinBetaDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	a, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	b, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[3])
	if errb != nil {
		return *errb
	}
	low, high := 0.0, 1.0
	if len(args) >= 5 && !argMissing(args, 4) {
		low, errv = vm.numOf(args[4])
		if errv != nil {
			return *errv
		}
	}
	if len(args) >= 6 && !argMissing(args, 5) {
		high, errv = vm.numOf(args[5])
		if errv != nil {
			return *errv
		}
	}
	if a <= 0 || b <= 0 || low >= high || x < low || x > high {
		return cell.NewError(cell.ErrNum)
	}
	y := (x - low) / (high - low)
	if cumulative {
		return cell.NewNumber(regularizedBeta(a, b, y))
	}
	if y <= 0 || y >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	lg, _ := math.Lgamma(a + b)
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	dens := math.Exp((a-1)*math.Log(y)+(b-1)*math.Log1p(-y)+lg-la-lb) / (high - low)
	if math.IsNaN(dens) || math.IsInf(dens, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(dens)
}

func betaInvValue(p, a, b, low, high float64) (float64, cell.ErrorCode) {
	if a <= 0 || b <= 0 || low >= high || p < 0 || p > 1 {
		return 0, cell.ErrNum
	}
	if p == 0 {
		return low, cell.ErrNone
	}
	if p == 1 {
		return high, cell.ErrNone
	}
	y, _ := invertCDF(func(v float64) float64 { return regularizedBeta(a, b, v) }, p, 0, 1)
	return low + y*(high-low), cell.ErrNone
}

func builtinBetaInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	a, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	b, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	low, high := 0.0, 1.0
	if len(args) >= 4 && !argMissing(args, 3) {
		low, errv = vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
	}
	if len(args) >= 5 && !argMissing(args, 4) {
		high, errv = vm.numOf(args[4])
		if errv != nil {
			return *errv
		}
	}
	out, ec := betaInvValue(p, a, b, low, high)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

// ---------------------------------------------------------------------------
// Binomial distribution
// ---------------------------------------------------------------------------

func binomPMF(k, n float64, p float64) float64 {
	if p == 0 {
		if k == 0 {
			return 1
		}
		return 0
	}
	if p == 1 {
		if k == n {
			return 1
		}
		return 0
	}
	return math.Exp(logComb(n, k) + k*math.Log(p) + (n-k)*math.Log1p(-p))
}

func binomCDF(k, n, p float64) float64 {
	if k < 0 {
		return 0
	}
	if k >= n {
		return 1
	}
	if p == 0 {
		return 1
	}
	if p == 1 {
		return 0
	}
	return regularizedBeta(n-k, k+1, 1-p)
}

func builtinBinomDist(vm *VM, args []Value) cell.CellValue {
	kRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	nRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	p, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[3])
	if errb != nil {
		return *errb
	}
	if !finiteNum(kRaw) || !finiteNum(nRaw) || !finiteNum(p) {
		return cell.NewError(cell.ErrNum)
	}
	k, n := math.Trunc(kRaw), math.Trunc(nRaw)
	if k < 0 || n < 0 || k > n || p < 0 || p > 1 {
		return cell.NewError(cell.ErrNum)
	}
	var out float64
	if cumulative {
		out = binomCDF(k, n, p)
	} else {
		out = binomPMF(k, n, p)
	}
	if !finiteNum(out) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinBinomDistRange(vm *VM, args []Value) cell.CellValue {
	nRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	p, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	s1Raw, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	s2Raw := s1Raw
	if len(args) >= 4 && !argMissing(args, 3) {
		s2Raw, errv = vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
	}
	if !finiteNum(nRaw) || !finiteNum(p) || !finiteNum(s1Raw) || !finiteNum(s2Raw) {
		return cell.NewError(cell.ErrNum)
	}
	n, s1, s2 := math.Trunc(nRaw), math.Trunc(s1Raw), math.Trunc(s2Raw)
	if n < 0 || p < 0 || p > 1 || s1 < 0 || s1 > n || s2 < s1 || s2 > n {
		return cell.NewError(cell.ErrNum)
	}
	sum := binomCDF(s2, n, p) - binomCDF(s1-1, n, p)
	if sum < 0 {
		sum = 0
	}
	if sum > 1 {
		sum = 1
	}
	return cell.NewNumber(sum)
}

func builtinBinomInv(vm *VM, args []Value) cell.CellValue {
	nRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	p, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	alpha, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if !finiteNum(nRaw) || !finiteNum(p) || !finiteNum(alpha) {
		return cell.NewError(cell.ErrNum)
	}
	n := math.Trunc(nRaw)
	if n < 0 || p < 0 || p > 1 || alpha < 0 || alpha > 1 {
		return cell.NewError(cell.ErrNum)
	}
	if n > 1e15 {
		return cell.NewError(cell.ErrNum)
	}
	lo, hi := 0.0, n
	for lo < hi {
		mid := math.Floor((lo + hi) / 2)
		if binomCDF(mid, n, p) >= alpha {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return cell.NewNumber(lo)
}

// ---------------------------------------------------------------------------
// Chi-square, F, T, and normal confidence distributions
// ---------------------------------------------------------------------------

func chiSqCDF(x, df float64) float64 {
	if x <= 0 {
		return 0
	}
	return regularizedGammaP(df/2, x/2)
}

func chiSqInvValue(p, df float64) (float64, cell.ErrorCode) {
	if p < 0 || p > 1 || df < 1 {
		return 0, cell.ErrNum
	}
	if p == 0 {
		return 0, cell.ErrNone
	}
	if p == 1 {
		return 0, cell.ErrNum
	}
	hi := df
	for chiSqCDF(hi, df) < p && hi < 1e300 {
		hi *= 2
	}
	out, _ := invertCDF(func(v float64) float64 { return chiSqCDF(v, df) }, p, 0, hi)
	return out, cell.ErrNone
}

func builtinChiSqDistRT(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	df := math.Trunc(dfRaw)
	if x < 0 || df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(1 - chiSqCDF(x, df))
}

func builtinChiSqInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	out, ec := chiSqInvValue(p, math.Trunc(dfRaw))
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinChiSqInvRT(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if p <= 0 || p >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	out, ec := chiSqInvValue(1-p, math.Trunc(dfRaw))
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinChiSqTest(vm *VM, args []Value) cell.CellValue {
	ra, ca, va := vm.rectCells(args[0])
	rb, cb, vb := vm.rectCells(args[1])
	if ra != rb || ca != cb || ra*ca < 2 {
		return cell.NewError(cell.ErrNA)
	}
	stat := 0.0
	for i := range va {
		if va[i].Type == cell.TypeError {
			return va[i]
		}
		if vb[i].Type == cell.TypeError {
			return vb[i]
		}
		obs, ec1 := cell.ToNumber(va[i], vm.resolve)
		exp, ec2 := cell.ToNumber(vb[i], vm.resolve)
		if ec1 != cell.ErrNone || ec2 != cell.ErrNone {
			return cell.NewError(cell.ErrValue)
		}
		if exp <= 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		d := obs - exp
		stat += d * d / exp
	}
	var df float64
	switch {
	case ra == 1:
		df = float64(ca - 1)
	case ca == 1:
		df = float64(ra - 1)
	default:
		df = float64((ra - 1) * (ca - 1))
	}
	if df < 1 {
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewNumber(1 - chiSqCDF(stat, df))
}

func fCDF(x, d1, d2 float64) float64 {
	if x <= 0 {
		return 0
	}
	denom := d1*x + d2
	if math.IsInf(denom, 0) {
		return 1
	}
	return regularizedBeta(d1/2, d2/2, d1*x/denom)
}

func fInvValue(p, d1, d2 float64) (float64, cell.ErrorCode) {
	if p < 0 || p > 1 || d1 < 1 || d2 < 1 {
		return 0, cell.ErrNum
	}
	if p == 0 {
		return 0, cell.ErrNone
	}
	if p == 1 {
		return 0, cell.ErrNum
	}
	hi := 1.0
	for fCDF(hi, d1, d2) < p && hi < 1e300 {
		hi *= 2
	}
	out, _ := invertCDF(func(v float64) float64 { return fCDF(v, d1, d2) }, p, 0, hi)
	return out, cell.ErrNone
}

func builtinFDistRT(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	d1, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	d2, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if x < 0 || d1 < 1 || d2 < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(1 - fCDF(x, math.Trunc(d1), math.Trunc(d2)))
}

func builtinFInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	d1, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	d2, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	out, ec := fInvValue(p, math.Trunc(d1), math.Trunc(d2))
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinFInvRT(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if p <= 0 || p >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	argsCopy := append([]Value(nil), args...)
	argsCopy[0] = Value{Val: cell.NewNumber(1 - p)}
	return builtinFInv(vm, argsCopy)
}

func builtinFTest(vm *VM, args []Value) cell.CellValue {
	xs, errp := flattenedNumbers(vm, args[0])
	if errp != nil {
		return *errp
	}
	ys, errp := flattenedNumbers(vm, args[1])
	if errp != nil {
		return *errp
	}
	n1, n2 := len(xs), len(ys)
	if n1 < 2 || n2 < 2 {
		return cell.NewError(cell.ErrDiv0)
	}
	v1, _ := varianceOf(xs, true)
	v2, _ := varianceOf(ys, true)
	if v1 == 0 || v2 == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	f := v1 / v2
	d1, d2 := float64(n1-1), float64(n2-1)
	cdf := fCDF(f, d1, d2)
	p := 2 * math.Min(cdf, 1-cdf)
	if p > 1 {
		p = 1
	}
	return cell.NewNumber(p)
}

func tInverse(p, df float64) (float64, cell.ErrorCode) {
	if p <= 0 || p >= 1 || df < 1 {
		return 0, cell.ErrNum
	}
	if p == 0.5 {
		return 0, cell.ErrNone
	}
	if p < 0.5 {
		return -tQuantile(1-p, df), cell.ErrNone
	}
	return tQuantile(p, df), cell.ErrNone
}

func builtinTDistRT(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	df := math.Trunc(dfRaw)
	if df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(1 - tDistributionCDF(x, df))
}

func builtinTDist2T(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	df := math.Trunc(dfRaw)
	if x < 0 || df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(2 * (1 - tDistributionCDF(x, df)))
}

func builtinTInv2T(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	dfRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	df := math.Trunc(dfRaw)
	if p <= 0 || p > 1 || df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	if p == 1 {
		return cell.NewNumber(0)
	}
	out, ec := tInverse(1-p/2, df)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinTTest(vm *VM, args []Value) cell.CellValue {
	tails, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	typ, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	tailsI, typI := int(math.Trunc(tails)), int(math.Trunc(typ))
	if (tailsI != 1 && tailsI != 2) || typI < 1 || typI > 3 {
		return cell.NewError(cell.ErrNum)
	}
	var tVal, df float64
	switch typI {
	case 1:
		xs, ys, errp := vm.pairedNumbers(args[0], args[1])
		if errp != nil {
			return *errp
		}
		n := len(xs)
		if n < 2 {
			return cell.NewError(cell.ErrDiv0)
		}
		diffs := make([]float64, n)
		mean := 0.0
		for i := range xs {
			diffs[i] = xs[i] - ys[i]
			mean += diffs[i]
		}
		mean /= float64(n)
		ss := 0.0
		for _, d := range diffs {
			ss += (d - mean) * (d - mean)
		}
		sd := math.Sqrt(ss / float64(n-1))
		if sd == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		tVal = mean / (sd / math.Sqrt(float64(n)))
		df = float64(n - 1)
	case 2, 3:
		xs, errp := flattenedNumbers(vm, args[0])
		if errp != nil {
			return *errp
		}
		ys, errp := flattenedNumbers(vm, args[1])
		if errp != nil {
			return *errp
		}
		n1, n2 := len(xs), len(ys)
		if n1 < 2 || n2 < 2 {
			return cell.NewError(cell.ErrDiv0)
		}
		m1, m2 := 0.0, 0.0
		for _, x := range xs {
			m1 += x
		}
		for _, y := range ys {
			m2 += y
		}
		m1 /= float64(n1)
		m2 /= float64(n2)
		v1, _ := varianceOf(xs, true)
		v2, _ := varianceOf(ys, true)
		if typI == 2 {
			sp2 := (float64(n1-1)*v1 + float64(n2-1)*v2) / float64(n1+n2-2)
			if sp2 == 0 {
				return cell.NewError(cell.ErrDiv0)
			}
			tVal = (m1 - m2) / math.Sqrt(sp2*(1/float64(n1)+1/float64(n2)))
			df = float64(n1 + n2 - 2)
		} else {
			s1, s2 := v1/float64(n1), v2/float64(n2)
			den := s1 + s2
			if den == 0 {
				return cell.NewError(cell.ErrDiv0)
			}
			tVal = (m1 - m2) / math.Sqrt(den)
			df = den * den / (s1*s1/float64(n1-1) + s2*s2/float64(n2-1))
		}
	}
	p := 1 - tDistributionCDF(math.Abs(tVal), df)
	if tailsI == 2 {
		p *= 2
	}
	return cell.NewNumber(p)
}

func builtinZTest(vm *VM, args []Value) cell.CellValue {
	nums, errp := flattenedNumbers(vm, args[0])
	if errp != nil {
		return *errp
	}
	n := len(nums)
	if n == 0 {
		return cell.NewError(cell.ErrNA)
	}
	x, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	mean := 0.0
	for _, v := range nums {
		mean += v
	}
	mean /= float64(n)
	var sigma float64
	if len(args) >= 3 && !argMissing(args, 2) {
		sigma, errv = vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		if sigma <= 0 {
			return cell.NewError(cell.ErrNum)
		}
	} else {
		if n < 2 {
			return cell.NewError(cell.ErrDiv0)
		}
		v, ec := varianceOf(nums, true)
		if ec != cell.ErrNone || v == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		sigma = math.Sqrt(v)
	}
	z := (mean - x) / (sigma / math.Sqrt(float64(n)))
	return cell.NewNumber(1 - normalCDF(z))
}

func builtinConfidenceNorm(vm *VM, args []Value) cell.CellValue {
	alpha, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	sd, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	sizeRaw, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	size := math.Trunc(sizeRaw)
	if alpha <= 0 || alpha >= 1 || sd <= 0 || size < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(normalInv(1-alpha/2) * sd / math.Sqrt(size))
}

func builtinConfidenceT(vm *VM, args []Value) cell.CellValue {
	alpha, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	sd, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	sizeRaw, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	size := math.Trunc(sizeRaw)
	if alpha <= 0 || alpha >= 1 || sd <= 0 || size < 2 {
		return cell.NewError(cell.ErrNum)
	}
	t, ec := tInverse(1-alpha/2, size-1)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(t * sd / math.Sqrt(size))
}

// ---------------------------------------------------------------------------
// Exponential, gamma, log-normal, negative binomial, Poisson, Weibull
// ---------------------------------------------------------------------------

func builtinExponDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	lambda, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[2])
	if errb != nil {
		return *errb
	}
	if x < 0 || lambda <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	if cumulative {
		return cell.NewNumber(1 - math.Exp(-lambda*x))
	}
	return cell.NewNumber(lambda * math.Exp(-lambda*x))
}

func builtinGamma(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x <= 0 && x == math.Trunc(x) {
		return cell.NewError(cell.ErrNum)
	}
	out := math.Gamma(x)
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinGammaLn(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	lg, _ := math.Lgamma(x)
	if math.IsNaN(lg) || math.IsInf(lg, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(lg)
}

func gammaCDF(x, alpha, beta float64) float64 {
	if x <= 0 {
		return 0
	}
	return regularizedGammaP(alpha, x/beta)
}

func builtinGammaDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	alpha, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	beta, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[3])
	if errb != nil {
		return *errb
	}
	if x < 0 || alpha <= 0 || beta <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	if cumulative {
		return cell.NewNumber(gammaCDF(x, alpha, beta))
	}
	if x == 0 {
		if alpha < 1 {
			return cell.NewError(cell.ErrNum)
		}
		if alpha == 1 {
			return cell.NewNumber(1 / beta)
		}
		return cell.NewNumber(0)
	}
	lg, _ := math.Lgamma(alpha)
	dens := math.Exp((alpha-1)*math.Log(x) - x/beta - alpha*math.Log(beta) - lg)
	if math.IsNaN(dens) || math.IsInf(dens, 0) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(dens)
}

func gammaInvValue(p, alpha, beta float64) (float64, cell.ErrorCode) {
	if p < 0 || p > 1 || alpha <= 0 || beta <= 0 {
		return 0, cell.ErrNum
	}
	if p == 0 {
		return 0, cell.ErrNone
	}
	if p == 1 {
		return 0, cell.ErrNum
	}
	hi := alpha * beta
	if hi <= 0 {
		hi = 1
	}
	for gammaCDF(hi, alpha, beta) < p && hi < 1e300 {
		hi *= 2
	}
	out, _ := invertCDF(func(v float64) float64 { return gammaCDF(v, alpha, beta) }, p, 0, hi)
	return out, cell.ErrNone
}

func builtinGammaInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	alpha, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	beta, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	out, ec := gammaInvValue(p, alpha, beta)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinHypGeomDist(vm *VM, args []Value) cell.CellValue {
	sRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	nRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	popS, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	popN, errv := vm.numOf(args[3])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[4])
	if errb != nil {
		return *errb
	}
	if !finiteNum(sRaw) || !finiteNum(nRaw) || !finiteNum(popS) || !finiteNum(popN) {
		return cell.NewError(cell.ErrNum)
	}
	s, n, m, N := math.Trunc(sRaw), math.Trunc(nRaw), math.Trunc(popS), math.Trunc(popN)
	if s < 0 || n <= 0 || m <= 0 || N <= 0 || n > N || m > N || s > n || s > m {
		return cell.NewError(cell.ErrNum)
	}
	pmf := func(k float64) float64 {
		if k > n || k > m || n-k > N-m || k < 0 {
			return 0
		}
		return math.Exp(logComb(m, k) + logComb(N-m, n-k) - logComb(N, n))
	}
	if cumulative {
		kMin := math.Max(0, n-(N-m))
		kMax := math.Min(n, m)
		if s < kMin {
			return cell.NewNumber(0)
		}
		if s >= kMax {
			return cell.NewNumber(1)
		}
		lowerTerms := s - kMin + 1
		upperTerms := kMax - s
		if lowerTerms <= upperTerms {
			if lowerTerms > maxDistIterations {
				return cell.NewError(cell.ErrNum)
			}
			sum := 0.0
			for k := kMin; k <= s; k++ {
				sum += pmf(k)
			}
			return cell.NewNumber(sum)
		}
		if upperTerms > maxDistIterations {
			return cell.NewError(cell.ErrNum)
		}
		sum := 0.0
		for k := s + 1; k <= kMax; k++ {
			sum += pmf(k)
		}
		return cell.NewNumber(1 - sum)
	}
	return cell.NewNumber(pmf(s))
}

func builtinLogNormDist(vm *VM, args []Value) cell.CellValue {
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
	if x <= 0 || sd <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	z := (math.Log(x) - mean) / sd
	if cumulative {
		return cell.NewNumber(normalCDF(z))
	}
	return cell.NewNumber(normalPDF(z) / (x * sd))
}

func builtinLogNormInv(vm *VM, args []Value) cell.CellValue {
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
	return cell.NewNumber(math.Exp(mean + sd*normalInv(p)))
}

func builtinNegBinomDist(vm *VM, args []Value) cell.CellValue {
	fRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	sRaw, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	p, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[3])
	if errb != nil {
		return *errb
	}
	if !finiteNum(fRaw) || !finiteNum(sRaw) || !finiteNum(p) {
		return cell.NewError(cell.ErrNum)
	}
	f, s := math.Trunc(fRaw), math.Trunc(sRaw)
	if f < 0 || s < 1 || p <= 0 || p >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	pmf := func(k float64) float64 {
		return math.Exp(logComb(k+s-1, k) + s*math.Log(p) + k*math.Log1p(-p))
	}
	if cumulative {
		return cell.NewNumber(regularizedBeta(s, f+1, p))
	}
	return cell.NewNumber(pmf(f))
}

func builtinPoissonDist(vm *VM, args []Value) cell.CellValue {
	xRaw, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	mean, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[2])
	if errb != nil {
		return *errb
	}
	if !finiteNum(xRaw) || !finiteNum(mean) {
		return cell.NewError(cell.ErrNum)
	}
	x := math.Trunc(xRaw)
	if x < 0 || mean < 0 {
		return cell.NewError(cell.ErrNum)
	}
	pmf := func(k float64) float64 {
		if mean == 0 {
			if k == 0 {
				return 1
			}
			return 0
		}
		lg, _ := math.Lgamma(k + 1)
		return math.Exp(-mean + k*math.Log(mean) - lg)
	}
	if cumulative {
		if mean == 0 {
			return cell.NewNumber(1)
		}
		out := 1 - regularizedGammaP(x+1, mean)
		if out < 0 {
			out = 0
		}
		if out > 1 {
			out = 1
		}
		return cell.NewNumber(out)
	}
	out := pmf(x)
	if !finiteNum(out) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(out)
}

func builtinWeibullDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	alpha, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	beta, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	cumulative, errb := vm.boolOf(args[3])
	if errb != nil {
		return *errb
	}
	if x < 0 || alpha <= 0 || beta <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	if cumulative {
		return cell.NewNumber(1 - math.Exp(-math.Pow(x/beta, alpha)))
	}
	if x == 0 {
		if alpha < 1 {
			return cell.NewError(cell.ErrNum)
		}
		if alpha == 1 {
			return cell.NewNumber(1 / beta)
		}
		return cell.NewNumber(0)
	}
	return cell.NewNumber((alpha / math.Pow(beta, alpha)) * math.Pow(x, alpha-1) *
		math.Exp(-math.Pow(x/beta, alpha)))
}

func builtinFisher(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if x <= -1 || x >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(0.5 * math.Log((1+x)/(1-x)))
}

func builtinFisherInv(vm *VM, args []Value) cell.CellValue {
	y, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(math.Tanh(y))
}
