package formula

import (
	"math"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ---------------------------------------------------------------------------
// Descriptive statistics
// ---------------------------------------------------------------------------

func builtinGeoMean(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	sumLog := 0.0
	for _, x := range nums {
		if x <= 0 {
			return cell.NewError(cell.ErrNum)
		}
		sumLog += math.Log(x)
	}
	return cell.NewNumber(math.Exp(sumLog / float64(len(nums))))
}

func builtinHarMean(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	invSum := 0.0
	for _, x := range nums {
		if x <= 0 {
			return cell.NewError(cell.ErrNum)
		}
		invSum += 1 / x
	}
	return cell.NewNumber(float64(len(nums)) / invSum)
}

func builtinTrimMean(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args[:1])
	if errp != nil {
		return *errp
	}
	percent, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if percent < 0 || percent >= 1 || len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	n := len(nums)
	k := int(math.Floor(float64(n) * percent))
	if k%2 == 1 {
		k--
	}
	if k >= n {
		return cell.NewError(cell.ErrNum)
	}
	sort.Float64s(nums)
	kept := nums[k/2 : n-k/2]
	sum := 0.0
	for _, x := range kept {
		sum += x
	}
	return cell.NewNumber(sum / float64(len(kept)))
}

func skewValue(vm *VM, args []Value, population bool) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	n := len(nums)
	if n < 3 {
		return cell.NewError(cell.ErrDiv0)
	}
	mean := 0.0
	for _, x := range nums {
		mean += x
	}
	mean /= float64(n)
	v, ec := varianceOf(nums, !population)
	if ec != cell.ErrNone || v == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	sd := math.Sqrt(v)
	sum := 0.0
	for _, x := range nums {
		z := (x - mean) / sd
		sum += z * z * z
	}
	if population {
		return cell.NewNumber(sum / float64(n))
	}
	nf := float64(n)
	return cell.NewNumber(nf / ((nf - 1) * (nf - 2)) * sum)
}

func builtinSkew(vm *VM, args []Value) cell.CellValue {
	return skewValue(vm, args, false)
}

func builtinSkewP(vm *VM, args []Value) cell.CellValue {
	return skewValue(vm, args, true)
}

func builtinKurt(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	n := len(nums)
	if n < 4 {
		return cell.NewError(cell.ErrDiv0)
	}
	mean := 0.0
	for _, x := range nums {
		mean += x
	}
	mean /= float64(n)
	v, ec := varianceOf(nums, true)
	if ec != cell.ErrNone || v == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	sd := math.Sqrt(v)
	sum := 0.0
	for _, x := range nums {
		z := (x - mean) / sd
		sum += z * z * z * z
	}
	nf := float64(n)
	out := nf*(nf+1)/((nf-1)*(nf-2)*(nf-3))*sum -
		3*(nf-1)*(nf-1)/((nf-2)*(nf-3))
	return cell.NewNumber(out)
}

func builtinStandardize(vm *VM, args []Value) cell.CellValue {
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
	if sd <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber((x - mean) / sd)
}

func percentRankValue(vm *VM, args []Value, exclusive bool) cell.CellValue {
	nums, errp := vm.statNumbers(args[:1])
	if errp != nil {
		return *errp
	}
	x, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	sig := 3
	if len(args) >= 3 && !argMissing(args, 2) {
		s, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		sig = int(math.Trunc(s))
		if sig < 1 {
			return cell.NewError(cell.ErrNum)
		}
	}
	n := len(nums)
	if n == 0 {
		return cell.NewError(cell.ErrNum)
	}
	sort.Float64s(nums)
	if x < nums[0] || x > nums[n-1] {
		return cell.NewError(cell.ErrNA)
	}
	if n == 1 {
		if x == nums[0] {
			return cell.NewNumber(1)
		}
		return cell.NewError(cell.ErrNA)
	}
	var rank float64
	if exclusive {
		switch x {
		case nums[0]:
			rank = 1 / float64(n+1)
		case nums[n-1]:
			rank = float64(n) / float64(n+1)
		default:
			idx := sort.SearchFloat64s(nums, x)
			if idx < n && nums[idx] == x {
				rank = float64(idx+1) / float64(n+1)
			} else {
				lo, hi := nums[idx-1], nums[idx]
				frac := (x - lo) / (hi - lo)
				rank = (float64(idx-1) + frac + 1) / float64(n+1)
			}
		}
	} else {
		idx := sort.SearchFloat64s(nums, x)
		if idx < n && nums[idx] == x {
			rank = float64(idx) / float64(n-1)
		} else {
			lo, hi := nums[idx-1], nums[idx]
			frac := (x - lo) / (hi - lo)
			rank = (float64(idx-1) + frac) / float64(n-1)
		}
	}
	scale := math.Pow(10, float64(sig))
	return cell.NewNumber(math.Trunc(rank*scale) / scale)
}

func builtinPercentRankInc(vm *VM, args []Value) cell.CellValue {
	return percentRankValue(vm, args, false)
}

func builtinPercentRankExc(vm *VM, args []Value) cell.CellValue {
	return percentRankValue(vm, args, true)
}

func builtinFrequency(vm *VM, args []Value) cell.CellValue {
	data, _, errp := flattenNumericCells(vm, args[0])
	if errp != nil {
		return *errp
	}
	// Excel ignores error values in the bins array (they are dropped from the
	// computed distribution), while errors in the data array propagate.
	bins, _, errp := flattenNumericBins(vm, args[1])
	if errp != nil {
		return *errp
	}
	if len(bins) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	order := make([]int, len(bins))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return bins[order[i]] < bins[order[j]] })
	counts := make([]float64, len(bins)+1)
	prev := 0
	for _, bi := range order {
		c := 0
		for _, d := range data {
			if d <= bins[bi] {
				c++
			}
		}
		counts[bi] = float64(c - prev)
		prev = c
	}
	counts[len(bins)] = float64(len(data) - prev)
	out := make([]cell.CellValue, len(bins)+1)
	for i, c := range counts {
		out[i] = cell.NewNumber(c)
	}
	return vm.newArray(len(out), 1, out)
}

// flattenNumericCells returns numeric cell values from a range/array, skipping
// non-numeric entries and propagating errors.
func flattenNumericCells(vm *VM, v Value) ([]float64, int, *cell.CellValue) {
	rows, cols, vals := vm.rectCells(v)
	out := make([]float64, 0, len(vals))
	for _, cv := range vals {
		if cv.Type == cell.TypeError {
			e := cv
			return nil, 0, &e
		}
		if cv.Type == cell.TypeNumber {
			out = append(out, cv.Num)
		}
	}
	return out, rows * cols, nil
}

// flattenNumericBins is flattenNumericCells that drops error values instead of
// propagating them (Excel's FREQUENCY ignores error bins).
func flattenNumericBins(vm *VM, v Value) ([]float64, int, *cell.CellValue) {
	rows, cols, vals := vm.rectCells(v)
	out := make([]float64, 0, len(vals))
	for _, cv := range vals {
		if cv.Type == cell.TypeNumber {
			out = append(out, cv.Num)
		}
	}
	return out, rows * cols, nil
}

// ---------------------------------------------------------------------------
// Regression: LINEST / LOGEST / TREND / GROWTH / STEYX
// ---------------------------------------------------------------------------

type regObs struct {
	y []float64
	x [][]float64
}

type regFit struct {
	coefs        []float64 // predictor coefficients, original order
	intercept    float64
	hasIntercept bool
	n, p         int
	ssr          float64
	residuals    []float64
	sey          float64
	r2           float64
	fstat        float64
	df           float64
	seCoefs      []float64
	seIntercept  float64
	ssreg        float64
}

func (vm *VM) collectRegression(ysArg Value, xsArg Value, hasXs bool) (regObs, [2]int, *cell.CellValue) {
	yr, yc, yvals := vm.rectCells(ysArg)
	var obs regObs
	yShape := [2]int{yr, yc}
	if !hasXs {
		for i, cv := range yvals {
			if cv.Type == cell.TypeError {
				return obs, yShape, &cv
			}
			if cv.Type != cell.TypeNumber {
				continue
			}
			obs.y = append(obs.y, cv.Num)
			obs.x = append(obs.x, []float64{float64(i + 1)})
		}
		return obs, yShape, nil
	}
	xr, xc, xvals := vm.rectCells(xsArg)
	single := xr == 1 || xc == 1
	if single {
		if len(xvals) != len(yvals) {
			e := cell.NewError(cell.ErrRef)
			return obs, yShape, &e
		}
		for i, yv := range yvals {
			xv := xvals[i]
			if yv.Type == cell.TypeError {
				return obs, yShape, &yv
			}
			if xv.Type == cell.TypeError {
				return obs, yShape, &xv
			}
			if yv.Type != cell.TypeNumber || xv.Type != cell.TypeNumber {
				continue
			}
			obs.y = append(obs.y, yv.Num)
			obs.x = append(obs.x, []float64{xv.Num})
		}
		return obs, yShape, nil
	}
	// Multi-predictor: X is rows x predictors; y must have one value per row.
	if xr != yr && !(yr == 1 && yc == xr) {
		e := cell.NewError(cell.ErrRef)
		return obs, yShape, &e
	}
	if yr == 1 && yc == xr {
		for r := 0; r < xr; r++ {
			yv := yvals[r]
			if yv.Type == cell.TypeError {
				return obs, yShape, &yv
			}
			row := make([]float64, xc)
			ok := yv.Type == cell.TypeNumber
			for c := 0; c < xc; c++ {
				xv := xvals[r*xc+c]
				if xv.Type == cell.TypeError {
					return obs, yShape, &xv
				}
				if xv.Type != cell.TypeNumber {
					ok = false
					break
				}
				row[c] = xv.Num
			}
			if !ok {
				continue
			}
			obs.y = append(obs.y, yv.Num)
			obs.x = append(obs.x, row)
		}
		return obs, yShape, nil
	}
	if yc != 1 {
		e := cell.NewError(cell.ErrRef)
		return obs, yShape, &e
	}
	for r := 0; r < xr; r++ {
		yv := yvals[r*yc]
		if yv.Type == cell.TypeError {
			return obs, yShape, &yv
		}
		row := make([]float64, xc)
		ok := yv.Type == cell.TypeNumber
		for c := 0; c < xc; c++ {
			xv := xvals[r*xc+c]
			if xv.Type == cell.TypeError {
				return obs, yShape, &xv
			}
			if xv.Type != cell.TypeNumber {
				ok = false
				break
			}
			row[c] = xv.Num
		}
		if !ok {
			continue
		}
		obs.y = append(obs.y, yv.Num)
		obs.x = append(obs.x, row)
	}
	return obs, yShape, nil
}

func invertSquareMatrix(m [][]float64) ([][]float64, bool) {
	d := len(m)
	a := make([][]float64, d)
	inv := make([][]float64, d)
	for i := 0; i < d; i++ {
		a[i] = append([]float64(nil), m[i]...)
		inv[i] = make([]float64, d)
		inv[i][i] = 1
	}
	for col := 0; col < d; col++ {
		pivot := col
		maxAbs := math.Abs(a[col][col])
		for r := col + 1; r < d; r++ {
			if v := math.Abs(a[r][col]); v > maxAbs {
				maxAbs = v
				pivot = r
			}
		}
		if maxAbs < 1e-12 {
			return nil, false
		}
		if pivot != col {
			a[col], a[pivot] = a[pivot], a[col]
			inv[col], inv[pivot] = inv[pivot], inv[col]
		}
		p := a[col][col]
		for c := 0; c < d; c++ {
			a[col][c] /= p
			inv[col][c] /= p
		}
		for r := 0; r < d; r++ {
			if r == col {
				continue
			}
			f := a[r][col]
			if f == 0 {
				continue
			}
			for c := 0; c < d; c++ {
				a[r][c] -= f * a[col][c]
				inv[r][c] -= f * inv[col][c]
			}
		}
	}
	return inv, true
}

func fitRegression(obs regObs, hasIntercept bool) (regFit, cell.ErrorCode) {
	var out regFit
	n := len(obs.y)
	if n == 0 || len(obs.x) == 0 {
		return out, cell.ErrNum
	}
	p := len(obs.x[0])
	d := p
	if hasIntercept {
		d++
	}
	if d == 0 || n < d {
		return out, cell.ErrNum
	}
	out.n, out.p, out.hasIntercept = n, p, hasIntercept
	// Normal equations.
	mtm := make([][]float64, d)
	mty := make([]float64, d)
	for i := range mtm {
		mtm[i] = make([]float64, d)
	}
	rowVec := func(row []float64) []float64 {
		z := make([]float64, d)
		copy(z, row)
		if hasIntercept {
			z[p] = 1
		}
		return z
	}
	for i := 0; i < n; i++ {
		z := rowVec(obs.x[i])
		for a := 0; a < d; a++ {
			mty[a] += z[a] * obs.y[i]
			for b := 0; b < d; b++ {
				mtm[a][b] += z[a] * z[b]
			}
		}
	}
	inv, ok := invertSquareMatrix(mtm)
	if !ok {
		return out, cell.ErrNum
	}
	coef := make([]float64, d)
	for i := 0; i < d; i++ {
		sum := 0.0
		for j := 0; j < d; j++ {
			sum += inv[i][j] * mty[j]
		}
		coef[i] = sum
	}
	out.coefs = append([]float64(nil), coef[:p]...)
	if hasIntercept {
		out.intercept = coef[p]
	}
	// Residuals and sums of squares.
	ssr := 0.0
	out.residuals = make([]float64, n)
	for i := 0; i < n; i++ {
		pred := out.intercept
		for j := 0; j < p; j++ {
			pred += out.coefs[j] * obs.x[i][j]
		}
		r := obs.y[i] - pred
		out.residuals[i] = r
		ssr += r * r
	}
	out.ssr = ssr
	out.df = float64(n - d)
	sst := 0.0
	if hasIntercept {
		mean := 0.0
		for _, y := range obs.y {
			mean += y
		}
		mean /= float64(n)
		for _, y := range obs.y {
			sst += (y - mean) * (y - mean)
		}
	} else {
		for _, y := range obs.y {
			sst += y * y
		}
	}
	if sst > 0 {
		out.r2 = 1 - ssr/sst
	} else if ssr == 0 {
		out.r2 = 1
	}
	out.ssreg = sst - ssr
	out.seCoefs = make([]float64, p)
	if out.df > 0 {
		out.sey = math.Sqrt(ssr / out.df)
		var2 := out.sey * out.sey
		for j := 0; j < p; j++ {
			out.seCoefs[j] = math.Sqrt(math.Max(0, inv[j][j]*var2))
		}
		if hasIntercept {
			out.seIntercept = math.Sqrt(math.Max(0, inv[p][p]*var2))
		}
		if ssr > 0 && p > 0 {
			out.fstat = (out.ssreg / float64(p)) / (ssr / out.df)
		}
	}
	return out, cell.ErrNone
}

func linestArray(vm *VM, fit regFit, stats bool, exponential bool) cell.CellValue {
	conv := func(f float64) float64 {
		if exponential {
			return math.Exp(f)
		}
		return f
	}
	cols := fit.p + 1
	coefRow := make([]cell.CellValue, cols)
	seRow := make([]cell.CellValue, cols)
	for j := 0; j < fit.p; j++ {
		coefRow[fit.p-1-j] = cell.NewNumber(conv(fit.coefs[j]))
		seRow[fit.p-1-j] = cell.NewNumber(conv(fit.seCoefs[j]))
	}
	intercept := fit.intercept
	if !fit.hasIntercept {
		intercept = 0
	}
	coefRow[cols-1] = cell.NewNumber(conv(intercept))
	seRow[cols-1] = cell.NewNumber(conv(fit.seIntercept))
	if !stats {
		return vm.newArray(1, cols, coefRow)
	}
	out := make([]cell.CellValue, 5*cols)
	for i := range out {
		out[i] = cell.NewError(cell.ErrNA)
	}
	copy(out[0:cols], coefRow)
	copy(out[cols:2*cols], seRow)
	out[2*cols+0] = cell.NewNumber(fit.r2)
	if cols > 1 {
		out[2*cols+1] = cell.NewNumber(fit.sey)
	}
	out[3*cols+0] = cell.NewNumber(fit.fstat)
	if cols > 1 {
		out[3*cols+1] = cell.NewNumber(fit.df)
	}
	out[4*cols+0] = cell.NewNumber(fit.ssreg)
	if cols > 1 {
		out[4*cols+1] = cell.NewNumber(fit.ssr)
	}
	return vm.newArray(5, cols, out)
}

func builtinLinest(vm *VM, args []Value) cell.CellValue {
	hasXs := len(args) >= 2 && !argMissing(args, 1)
	var xs Value
	if hasXs {
		xs = args[1]
	}
	obs, _, errv := vm.collectRegression(args[0], xs, hasXs)
	if errv != nil {
		return *errv
	}
	constFlag := true
	if len(args) >= 3 && !argMissing(args, 2) {
		b, errb := vm.boolArg(args[2], true)
		if errb != nil {
			return *errb
		}
		constFlag = b
	}
	stats := false
	if len(args) >= 4 && !argMissing(args, 3) {
		b, errb := vm.boolArg(args[3], false)
		if errb != nil {
			return *errb
		}
		stats = b
	}
	fit, ec := fitRegression(obs, constFlag)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return linestArray(vm, fit, stats, false)
}

func builtinLogest(vm *VM, args []Value) cell.CellValue {
	hasXs := len(args) >= 2 && !argMissing(args, 1)
	var xs Value
	if hasXs {
		xs = args[1]
	}
	obs, _, errv := vm.collectRegression(args[0], xs, hasXs)
	if errv != nil {
		return *errv
	}
	for i := range obs.y {
		if obs.y[i] <= 0 {
			return cell.NewError(cell.ErrNum)
		}
		obs.y[i] = math.Log(obs.y[i])
	}
	constFlag := true
	if len(args) >= 3 && !argMissing(args, 2) {
		b, errb := vm.boolArg(args[2], true)
		if errb != nil {
			return *errb
		}
		constFlag = b
	}
	stats := false
	if len(args) >= 4 && !argMissing(args, 3) {
		b, errb := vm.boolArg(args[3], false)
		if errb != nil {
			return *errb
		}
		stats = b
	}
	fit, ec := fitRegression(obs, constFlag)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return linestArray(vm, fit, stats, true)
}

func trendValue(vm *VM, args []Value, exponential bool) cell.CellValue {
	hasXs := len(args) >= 2 && !argMissing(args, 1)
	var xs Value
	if hasXs {
		xs = args[1]
	}
	obs, yShape, errv := vm.collectRegression(args[0], xs, hasXs)
	if errv != nil {
		return *errv
	}
	if exponential {
		for i := range obs.y {
			if obs.y[i] <= 0 {
				return cell.NewError(cell.ErrNum)
			}
			obs.y[i] = math.Log(obs.y[i])
		}
	}
	constFlag := true
	if len(args) >= 4 && !argMissing(args, 3) {
		b, errb := vm.boolArg(args[3], true)
		if errb != nil {
			return *errb
		}
		constFlag = b
	}
	fit, ec := fitRegression(obs, constFlag)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	predict := func(x []float64) float64 {
		v := fit.intercept
		for j := 0; j < fit.p; j++ {
			v += fit.coefs[j] * x[j]
		}
		if exponential {
			v = math.Exp(v)
		}
		return v
	}
	hasNew := len(args) >= 3 && !argMissing(args, 2)
	if !hasNew {
		preds := make([]float64, 0, len(obs.x))
		for i := range obs.x {
			preds = append(preds, predict(obs.x[i]))
		}
		total := yShape[0] * yShape[1]
		if len(preds) == total && total > 0 {
			out := make([]cell.CellValue, len(preds))
			for i, v := range preds {
				out[i] = cell.NewNumber(v)
			}
			return vm.newArray(yShape[0], yShape[1], out)
		}
		out := make([]cell.CellValue, len(preds))
		for i, v := range preds {
			out[i] = cell.NewNumber(v)
		}
		return vm.newArray(len(out), 1, out)
	}
	nr, nc, nvals := vm.rectCells(args[2])
	if fit.p == 1 {
		out := make([]cell.CellValue, 0, len(nvals))
		for _, cv := range nvals {
			if cv.Type == cell.TypeError {
				return cv
			}
			f, ec := cell.ToNumber(cv, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(cell.ErrValue)
			}
			out = append(out, cell.NewNumber(predict([]float64{f})))
		}
		return vm.newArray(nr, nc, out)
	}
	if nc != fit.p {
		return cell.NewError(cell.ErrRef)
	}
	out := make([]cell.CellValue, nr)
	for r := 0; r < nr; r++ {
		row := make([]float64, nc)
		for c := 0; c < nc; c++ {
			cv := nvals[r*nc+c]
			if cv.Type == cell.TypeError {
				return cv
			}
			f, ec := cell.ToNumber(cv, vm.resolve)
			if ec != cell.ErrNone {
				return cell.NewError(cell.ErrValue)
			}
			row[c] = f
		}
		out[r] = cell.NewNumber(predict(row))
	}
	return vm.newArray(nr, 1, out)
}

func builtinTrend(vm *VM, args []Value) cell.CellValue {
	return trendValue(vm, args, false)
}

func builtinGrowth(vm *VM, args []Value) cell.CellValue {
	return trendValue(vm, args, true)
}

func builtinSteyx(vm *VM, args []Value) cell.CellValue {
	xs, ys, errp := vm.pairedNumbers(args[1], args[0])
	if errp != nil {
		return *errp
	}
	n := len(xs)
	if n < 3 {
		return cell.NewError(cell.ErrDiv0)
	}
	slope, intercept, errv := vm.linearFit(args[0], args[1])
	if errv != nil {
		return *errv
	}
	ss := 0.0
	for i := range xs {
		r := ys[i] - (intercept + slope*xs[i])
		ss += r * r
	}
	return cell.NewNumber(math.Sqrt(ss / float64(n-2)))
}

// ---------------------------------------------------------------------------
// Legacy aliases and A-variants
// ---------------------------------------------------------------------------

func builtinLegacyStdev(vm *VM, args []Value) cell.CellValue  { return statStdev(vm, args, true) }
func builtinLegacyStdevp(vm *VM, args []Value) cell.CellValue { return statStdev(vm, args, false) }
func builtinLegacyVar(vm *VM, args []Value) cell.CellValue    { return statVariance(vm, args, true) }
func builtinLegacyVarp(vm *VM, args []Value) cell.CellValue   { return statVariance(vm, args, false) }

func builtinLegacyMode(vm *VM, args []Value) cell.CellValue {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return *errp
	}
	return modeSingleOf(nums)
}

func builtinLegacyPercentile(vm *VM, args []Value) cell.CellValue {
	return builtinPercentileInc(vm, args)
}

func builtinLegacyQuartile(vm *VM, args []Value) cell.CellValue {
	return builtinQuartileInc(vm, args)
}

func builtinLegacyCovar(vm *VM, args []Value) cell.CellValue {
	return covariance(vm, args, false)
}

func builtinLegacyForecast(vm *VM, args []Value) cell.CellValue {
	return builtinForecastLinear(vm, args)
}

func builtinLegacyNormDist(vm *VM, args []Value) cell.CellValue { return builtinNormDist(vm, args) }
func builtinLegacyNormInv(vm *VM, args []Value) cell.CellValue  { return builtinNormInv(vm, args) }

func builtinLegacyNormSDist(vm *VM, args []Value) cell.CellValue {
	z, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	return cell.NewNumber(normalCDF(z))
}

func builtinLegacyNormSInv(vm *VM, args []Value) cell.CellValue { return builtinNormSInv(vm, args) }

func builtinLegacyTDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	df, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	tails, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	df = math.Trunc(df)
	t := math.Trunc(tails)
	if x < 0 || df < 1 || (t != 1 && t != 2) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(t * (1 - tDistributionCDF(x, df)))
}

func builtinLegacyTInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	df, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	if p <= 0 || p > 1 || df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	if p == 1 {
		return cell.NewNumber(0)
	}
	out, ec := tInverse(1-p/2, math.Trunc(df))
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinLegacyFDist(vm *VM, args []Value) cell.CellValue {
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

func builtinLegacyFInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if p <= 0 || p > 1 {
		return cell.NewError(cell.ErrNum)
	}
	d1, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	d2, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if p == 1 {
		return cell.NewNumber(0)
	}
	out, ec := fInvValue(1-p, math.Trunc(d1), math.Trunc(d2))
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinLegacyChiDist(vm *VM, args []Value) cell.CellValue {
	x, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	df, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	df = math.Trunc(df)
	if x < 0 || df < 1 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(1 - chiSqCDF(x, df))
}

func builtinLegacyChiInv(vm *VM, args []Value) cell.CellValue {
	p, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	if p <= 0 || p >= 1 {
		return cell.NewError(cell.ErrNum)
	}
	df, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	out, ec := chiSqInvValue(1-p, math.Trunc(df))
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(out)
}

func builtinLegacyBinomDist(vm *VM, args []Value) cell.CellValue {
	return builtinBinomDist(vm, args)
}

func builtinLegacyCritBinom(vm *VM, args []Value) cell.CellValue {
	return builtinBinomInv(vm, args)
}

func builtinLegacyPoisson(vm *VM, args []Value) cell.CellValue {
	return builtinPoissonDist(vm, args)
}

func builtinLegacyExponDist(vm *VM, args []Value) cell.CellValue {
	return builtinExponDist(vm, args)
}

func builtinLegacyWeibull(vm *VM, args []Value) cell.CellValue {
	return builtinWeibullDist(vm, args)
}

func builtinLegacyLogNormDist(vm *VM, args []Value) cell.CellValue {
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
	if x <= 0 || sd <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(normalCDF((math.Log(x) - mean) / sd))
}

func builtinLegacyLogInv(vm *VM, args []Value) cell.CellValue {
	return builtinLogNormInv(vm, args)
}

func builtinLegacyGammaDist(vm *VM, args []Value) cell.CellValue {
	return builtinGammaDist(vm, args)
}

func builtinLegacyGammaInv(vm *VM, args []Value) cell.CellValue {
	return builtinGammaInv(vm, args)
}

func builtinLegacyHypGeomDist(vm *VM, args []Value) cell.CellValue {
	argsCopy := append([]Value(nil), args...)
	argsCopy = append(argsCopy, Value{Val: cell.NewBool(false)})
	return builtinHypGeomDist(vm, argsCopy)
}

func builtinLegacyNegBinomDist(vm *VM, args []Value) cell.CellValue {
	argsCopy := append([]Value(nil), args...)
	argsCopy = append(argsCopy, Value{Val: cell.NewBool(false)})
	return builtinNegBinomDist(vm, argsCopy)
}

func builtinLegacyBetaDist(vm *VM, args []Value) cell.CellValue {
	// BETADIST(x, alpha, beta, [A], [B]) returns the cumulative distribution.
	cumulative := Value{Val: cell.NewBool(true)}
	newArgs := make([]Value, 0, len(args)+1)
	newArgs = append(newArgs, args[0], args[1], args[2], cumulative)
	if len(args) > 3 {
		newArgs = append(newArgs, args[3:]...)
	}
	return builtinBetaDist(vm, newArgs)
}

func builtinLegacyBetaInv(vm *VM, args []Value) cell.CellValue {
	return builtinBetaInv(vm, args)
}

func builtinLegacyConfidence(vm *VM, args []Value) cell.CellValue {
	return builtinConfidenceNorm(vm, args)
}

func (vm *VM) aVariantNumbers(args []Value) ([]float64, *cell.CellValue) {
	var out []float64
	var errVal *cell.CellValue
	for _, arg := range args {
		if errVal != nil {
			break
		}
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, func(c cell.CellValue) {
				if errVal != nil {
					return
				}
				switch c.Type {
				case cell.TypeError:
					e := c
					errVal = &e
				case cell.TypeNumber:
					out = append(out, c.Num)
				case cell.TypeBool:
					if c.Bool {
						out = append(out, 1)
					} else {
						out = append(out, 0)
					}
				case cell.TypeString:
					// Non-empty text cells count as zero in A-variants.
					if vm.resolve(c.Handle) != "" {
						out = append(out, 0)
					}
				}
			})
			continue
		}
		sv := arg.Val
		switch sv.Type {
		case cell.TypeError:
			e := sv
			errVal = &e
		case cell.TypeNumber:
			out = append(out, sv.Num)
		case cell.TypeBool:
			if sv.Bool {
				out = append(out, 1)
			} else {
				out = append(out, 0)
			}
		case cell.TypeString:
			f, ec := cell.ToNumber(sv, vm.resolve)
			if ec != cell.ErrNone {
				e := cell.NewError(cell.ErrValue)
				errVal = &e
			} else {
				out = append(out, f)
			}
		}
	}
	if errVal != nil {
		return nil, errVal
	}
	return out, nil
}

func aVariantStat(vm *VM, args []Value, sample, sqrt bool) cell.CellValue {
	nums, errp := vm.aVariantNumbers(args)
	if errp != nil {
		return *errp
	}
	v, ec := varianceOf(nums, sample)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	if sqrt {
		v = math.Sqrt(v)
	}
	return cell.NewNumber(v)
}

func builtinStdevA(vm *VM, args []Value) cell.CellValue  { return aVariantStat(vm, args, true, true) }
func builtinStdevPA(vm *VM, args []Value) cell.CellValue { return aVariantStat(vm, args, false, true) }
func builtinVarA(vm *VM, args []Value) cell.CellValue    { return aVariantStat(vm, args, true, false) }
func builtinVarPA(vm *VM, args []Value) cell.CellValue   { return aVariantStat(vm, args, false, false) }
