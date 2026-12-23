package formula

import (
	"math"
	"sort"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

type etsModel struct {
	values      []float64
	times       []float64
	alpha       float64
	beta        float64
	gamma       float64
	seasonality int
	step        float64
	level       float64
	trend       float64
	seasons     []float64
	fitted      []float64
	residuals   []float64
}

func etsInputs(vm *VM, valuesArg, timelineArg Value) (vals, times []float64, errv *cell.CellValue) {
	_, _, vcells := vm.rectCells(valuesArg)
	_, _, tcells := vm.rectCells(timelineArg)
	if len(vcells) != len(tcells) {
		e := cell.NewError(cell.ErrNA)
		return nil, nil, &e
	}
	for i := range vcells {
		if vcells[i].Type == cell.TypeError {
			e := vcells[i]
			return nil, nil, &e
		}
		if tcells[i].Type == cell.TypeError {
			e := tcells[i]
			return nil, nil, &e
		}
		if vcells[i].Type != cell.TypeNumber || tcells[i].Type != cell.TypeNumber {
			continue
		}
		vals = append(vals, vcells[i].Num)
		times = append(times, tcells[i].Num)
	}
	if len(vals) < 2 {
		e := cell.NewError(cell.ErrNum)
		return nil, nil, &e
	}
	// Sort by timeline if needed so model assumes increasing time.
	ordered := true
	for i := 1; i < len(times); i++ {
		if times[i] <= times[i-1] {
			ordered = false
			break
		}
	}
	if !ordered {
		idx := make([]int, len(times))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool { return times[idx[a]] < times[idx[b]] })
		sv := make([]float64, len(vals))
		st := make([]float64, len(times))
		for i, j := range idx {
			sv[i] = vals[j]
			st[i] = times[j]
		}
		vals, times = sv, st
		for i := 1; i < len(times); i++ {
			if times[i] <= times[i-1] {
				e := cell.NewError(cell.ErrNum)
				return nil, nil, &e
			}
		}
	}
	return vals, times, nil
}

func detectSeasonalityLength(vals []float64) int {
	n := len(vals)
	if n < 4 {
		return 1
	}
	mean := 0.0
	for _, v := range vals {
		mean += v
	}
	mean /= float64(n)
	bestLag, bestCorr := 1, 0.0
	maxLag := n / 2
	for lag := 2; lag <= maxLag; lag++ {
		var num, d1, d2 float64
		cnt := n - lag
		for i := 0; i < cnt; i++ {
			a := vals[i] - mean
			b := vals[i+lag] - mean
			num += a * b
			d1 += a * a
			d2 += b * b
		}
		if d1 == 0 || d2 == 0 {
			continue
		}
		corr := num / math.Sqrt(d1*d2)
		if corr > bestCorr {
			bestCorr = corr
			bestLag = lag
		}
	}
	if bestCorr >= 0.5 {
		return bestLag
	}
	return 1
}

func fitETS(vals, times []float64, m int) etsModel {
	n := len(vals)
	model := etsModel{
		values:      append([]float64(nil), vals...),
		times:       append([]float64(nil), times...),
		alpha:       0.3,
		beta:        0.1,
		gamma:       0,
		seasonality: m,
		fitted:      make([]float64, n),
		residuals:   make([]float64, n),
	}
	if n > 1 {
		model.step = (times[n-1] - times[0]) / float64(n-1)
	} else {
		model.step = 1
	}
	if model.step <= 0 {
		model.step = 1
	}
	if m <= 1 {
		model.seasonality = 1
		model.level = vals[0]
		model.trend = 0
		if n > 1 {
			model.trend = vals[1] - vals[0]
		}
		for t := 0; t < n; t++ {
			var f float64
			if t == 0 {
				f = model.level
			} else {
				f = model.level + model.trend
			}
			if t >= 1 {
				prev := model.level
				model.level = model.alpha*vals[t] + (1-model.alpha)*(model.level+model.trend)
				model.trend = model.beta*(model.level-prev) + (1-model.beta)*model.trend
			}
			model.fitted[t] = f
			model.residuals[t] = vals[t] - f
		}
		return model
	}
	if m > n {
		m = n
		model.seasonality = m
	}
	model.gamma = 0.1
	model.seasons = make([]float64, m)
	meanFirst := 0.0
	for i := 0; i < m; i++ {
		meanFirst += vals[i]
	}
	meanFirst /= float64(m)
	model.level = meanFirst
	for i := 0; i < m; i++ {
		model.seasons[i] = vals[i] - meanFirst
	}
	if n >= 2*m {
		meanSecond := 0.0
		for i := m; i < 2*m; i++ {
			meanSecond += vals[i]
		}
		meanSecond /= float64(m)
		model.trend = (meanSecond - meanFirst) / float64(m)
	} else if n > 1 {
		model.trend = (vals[n-1] - vals[0]) / float64(n-1)
	}
	for t := 0; t < n; t++ {
		s := t % m
		f := model.level + model.trend + model.seasons[s]
		if t < m {
			// Keep the initial cycle as the seasonal seed while still
			// filtering the level and trend through it.
			f = vals[t]
		}
		prev := model.level
		model.level = model.alpha*(vals[t]-model.seasons[s]) + (1-model.alpha)*(model.level+model.trend)
		model.trend = model.beta*(model.level-prev) + (1-model.beta)*model.trend
		model.seasons[s] = model.gamma*(vals[t]-model.level) + (1-model.gamma)*model.seasons[s]
		model.fitted[t] = f
		model.residuals[t] = vals[t] - f
	}
	return model
}

func (m etsModel) forecast(target float64) float64 {
	n := len(m.values)
	lastTime := m.times[n-1]
	h := (target - lastTime) / m.step
	if m.seasonality <= 1 {
		return m.level + m.trend*h
	}
	steps := int(math.Round(h))
	idx := (n + steps - 1) % m.seasonality
	if idx < 0 {
		idx += m.seasonality
	}
	return m.level + m.trend*h + m.seasons[idx]
}

func (vm *VM) parseETSSeasonality(args []Value, idx int, vals []float64) (int, *cell.CellValue) {
	if len(args) <= idx || argMissing(args, idx) {
		return detectSeasonalityLength(vals), nil
	}
	sv := vm.scalar(args[idx])
	if sv.Type == cell.TypeError {
		return 0, &sv
	}
	if sv.Type == cell.TypeString {
		if vm.resolve(sv.Handle) != "" {
			e := cell.NewError(cell.ErrValue)
			return 0, &e
		}
		return detectSeasonalityLength(vals), nil
	}
	f, ec := cell.ToNumber(sv, vm.resolve)
	if ec != cell.ErrNone {
		e := cell.NewError(cell.ErrValue)
		return 0, &e
	}
	if f == 0 {
		return detectSeasonalityLength(vals), nil
	}
	m := int(math.Trunc(f))
	if m < 1 {
		e := cell.NewError(cell.ErrNum)
		return 0, &e
	}
	return m, nil
}

func (vm *VM) validateETSCommonArgs(args []Value, dataIdx, aggIdx int) *cell.CellValue {
	if len(args) > dataIdx && !argMissing(args, dataIdx) {
		v, errv := vm.numOf(args[dataIdx])
		if errv != nil {
			return errv
		}
		if v != 0 && v != 1 {
			e := cell.NewError(cell.ErrNum)
			return &e
		}
	}
	if len(args) > aggIdx && !argMissing(args, aggIdx) {
		v, errv := vm.numOf(args[aggIdx])
		if errv != nil {
			return errv
		}
		n := int(math.Trunc(v))
		if float64(n) != v || n < 1 || n > 7 {
			e := cell.NewError(cell.ErrNum)
			return &e
		}
	}
	return nil
}

func builtinForecastETS(vm *VM, args []Value) cell.CellValue {
	target, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	vals, times, errv := etsInputs(vm, args[1], args[2])
	if errv != nil {
		return *errv
	}
	if errv := vm.validateETSCommonArgs(args, 4, 5); errv != nil {
		return *errv
	}
	m, errv := vm.parseETSSeasonality(args, 3, vals)
	if errv != nil {
		return *errv
	}
	model := fitETS(vals, times, m)
	return cell.NewNumber(model.forecast(target))
}

func builtinForecastETSConfint(vm *VM, args []Value) cell.CellValue {
	target, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	vals, times, errv := etsInputs(vm, args[1], args[2])
	if errv != nil {
		return *errv
	}
	conf := 0.95
	if len(args) >= 4 && !argMissing(args, 3) {
		c, errv := vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
		if c <= 0 || c >= 1 {
			return cell.NewError(cell.ErrNum)
		}
		conf = c
	}
	if errv := vm.validateETSCommonArgs(args, 5, 6); errv != nil {
		return *errv
	}
	m, errv := vm.parseETSSeasonality(args, 4, vals)
	if errv != nil {
		return *errv
	}
	model := fitETS(vals, times, m)
	ss := 0.0
	cnt := 0
	for i := 1; i < len(model.residuals); i++ {
		ss += model.residuals[i] * model.residuals[i]
		cnt++
	}
	se := 0.0
	if cnt > 0 {
		se = math.Sqrt(ss / float64(cnt))
	}
	z := normalInv(1 - (1-conf)/2)
	width := z * se * math.Sqrt(1+1/float64(len(vals)))
	_ = target
	return cell.NewNumber(width)
}

func builtinForecastETSSeasonality(vm *VM, args []Value) cell.CellValue {
	vals, _, errv := etsInputs(vm, args[0], args[1])
	if errv != nil {
		return *errv
	}
	if errv := vm.validateETSCommonArgs(args, 2, 3); errv != nil {
		return *errv
	}
	return cell.NewNumber(float64(detectSeasonalityLength(vals)))
}

func builtinForecastETSStat(vm *VM, args []Value) cell.CellValue {
	vals, times, errv := etsInputs(vm, args[0], args[1])
	if errv != nil {
		return *errv
	}
	statType, errv := vm.numOf(args[2])
	if errv != nil {
		return *errv
	}
	if errv := vm.validateETSCommonArgs(args, 4, 5); errv != nil {
		return *errv
	}
	m, errv := vm.parseETSSeasonality(args, 3, vals)
	if errv != nil {
		return *errv
	}
	model := fitETS(vals, times, m)
	switch int(math.Trunc(statType)) {
	case 1:
		return cell.NewNumber(model.alpha)
	case 2:
		return cell.NewNumber(model.beta)
	case 3:
		return cell.NewNumber(model.gamma)
	case 4: // MASE
		naive := 0.0
		cnt := 0
		for i := 1; i < len(vals); i++ {
			naive += math.Abs(vals[i] - vals[i-1])
			cnt++
		}
		if cnt == 0 {
			return cell.NewNumber(0)
		}
		naive /= float64(cnt)
		if naive == 0 {
			return cell.NewNumber(0)
		}
		mae := 0.0
		for _, r := range model.residuals {
			mae += math.Abs(r)
		}
		mae /= float64(len(model.residuals))
		return cell.NewNumber(mae / naive)
	case 5: // SMAPE
		sum := 0.0
		for i, r := range model.residuals {
			den := math.Abs(vals[i]) + math.Abs(model.fitted[i])
			if den != 0 {
				sum += math.Abs(r) / den
			}
		}
		return cell.NewNumber(200 * sum / float64(len(vals)))
	case 6: // MAE
		sum := 0.0
		for _, r := range model.residuals {
			sum += math.Abs(r)
		}
		return cell.NewNumber(sum / float64(len(model.residuals)))
	case 7: // RMSE
		sum := 0.0
		for _, r := range model.residuals {
			sum += r * r
		}
		return cell.NewNumber(math.Sqrt(sum / float64(len(model.residuals))))
	case 8:
		return cell.NewNumber(model.step)
	}
	return cell.NewError(cell.ErrNum)
}
