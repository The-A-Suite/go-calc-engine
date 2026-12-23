package engine

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// ErrGoalSeekNoRoot is returned when GoalSeek cannot bracket or converge on a
// root. The workbook is rolled back to its pre-solve state.
var ErrGoalSeekNoRoot = errors.New("engine: goal seek found no root")

const (
	// DefaultGoalSeekTolerance is the default convergence tolerance used by
	// GoalSeek.
	DefaultGoalSeekTolerance = 1e-7
	// DefaultGoalSeekMaxIterations is the default iteration limit used by
	// GoalSeek.
	DefaultGoalSeekMaxIterations = 100
	// DefaultGoalSeekMaxBracketExpansions is the default outward bracket
	// expansion limit used by GoalSeek.
	DefaultGoalSeekMaxBracketExpansions = 50
)

// GoalSeekMethod selects the root-finding algorithm used by
// GoalSeekWithOptions.
type GoalSeekMethod int

const (
	// GoalSeekBrent selects Brent's method (the default).
	GoalSeekBrent GoalSeekMethod = iota
	// GoalSeekBisection selects conservative bisection on the bracket.
	GoalSeekBisection
)

// GoalSeekOptions configures GoalSeekWithOptions. Zero values select the
// defaults used by GoalSeek (tolerance 1e-7, 100 iterations, Brent's method,
// automatic derivative-free bracket expansion around the changing cell's
// current value).
type GoalSeekOptions struct {
	// Tolerance is the convergence tolerance on |target-goal| and bracket width.
	Tolerance float64
	// MaxIterations bounds solver iterations.
	MaxIterations int
	// Method selects the root finder; the zero value selects GoalSeekBrent.
	Method GoalSeekMethod
	// UseBracket enables an explicit [Lower, Upper] bracket supplied by the
	// caller instead of automatic outward expansion.
	UseBracket   bool
	Lower, Upper float64
	// InitialStep overrides the first automatic bracket expansion step.
	InitialStep float64
	// MaxBracketExpansions bounds automatic outward bracket expansion.
	MaxBracketExpansions int
}

// DefaultGoalSeekOptions returns the defaults used by GoalSeek.
func DefaultGoalSeekOptions() GoalSeekOptions {
	return GoalSeekOptions{
		Tolerance:            DefaultGoalSeekTolerance,
		MaxIterations:        DefaultGoalSeekMaxIterations,
		MaxBracketExpansions: DefaultGoalSeekMaxBracketExpansions,
	}
}

// GoalSeek adjusts changing so that target evaluates to goal and returns the
// converged input value. It uses Brent's method with outward bracket expansion
// around changing's current value, committing the converged value on success
// and rolling the workbook back on failure.
func (wb *Workbook) GoalSeek(target cell.Coord, goal float64, changing cell.Coord) (float64, error) {
	return wb.GoalSeekWithOptions(target, goal, changing, DefaultGoalSeekOptions())
}

// GoalSeekWithOptions is GoalSeek with explicit tolerance, iteration, and
// derivative-free bracket options.
func (wb *Workbook) GoalSeekWithOptions(target cell.Coord, goal float64, changing cell.Coord, opts GoalSeekOptions) (float64, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(target.Sheet()) >= len(wb.sheets) {
		return 0, fmt.Errorf("engine: target sheet %d does not exist", target.Sheet())
	}
	if int(changing.Sheet()) >= len(wb.sheets) {
		return 0, fmt.Errorf("engine: changing sheet %d does not exist", changing.Sheet())
	}
	if opts.Method != GoalSeekBrent && opts.Method != GoalSeekBisection {
		return 0, fmt.Errorf("engine: unknown goal seek method %d", opts.Method)
	}
	if err := wb.checkCellEditableLocked(changing); err != nil {
		return 0, err
	}
	changing = wb.mergeAnchorLocked(changing)
	if wb.isGhostLocked(changing) {
		return 0, ErrSpillProtected
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) (float64, error) {
		wb.restoreStateLocked(pre)
		wb.publishLocked()
		return 0, err
	}

	eval := func(x float64) (float64, error) {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return math.NaN(), nil
		}
		wb.setValueLocked(changing, cell.NewNumber(x))
		if _, err := wb.calculateLocked(context.Background()); err != nil {
			return 0, err
		}
		v := wb.cellLocked(target)
		if v.Type != cell.TypeNumber {
			return math.NaN(), nil
		}
		return v.Num, nil
	}
	g := func(x float64) (float64, error) {
		v, err := eval(x)
		if err != nil {
			return 0, err
		}
		if math.IsNaN(v) {
			return math.NaN(), nil
		}
		return v - goal, nil
	}

	tol := opts.Tolerance
	if tol <= 0 || math.IsNaN(tol) || math.IsInf(tol, 0) {
		tol = DefaultGoalSeekTolerance
	}
	maxIter := opts.MaxIterations
	if maxIter <= 0 {
		maxIter = DefaultGoalSeekMaxIterations
	}
	maxExpansions := opts.MaxBracketExpansions
	if maxExpansions <= 0 {
		maxExpansions = DefaultGoalSeekMaxBracketExpansions
	}

	commitRoot := func(root float64) (float64, error) {
		if _, err := eval(root); err != nil {
			return rollback(err)
		}
		if wb.undoEnabled {
			wb.commitFullEditLocked("GoalSeek", pre)
		}
		return root, nil
	}

	x0 := 0.0
	if v := wb.cellLocked(changing); v.Type == cell.TypeNumber {
		x0 = v.Num
	}
	fa, err := g(x0)
	if err != nil {
		return rollback(err)
	}
	if !math.IsNaN(fa) && math.Abs(fa) <= tol {
		return commitRoot(x0)
	}

	var a, b, fb float64
	bracketed := false
	if opts.UseBracket {
		if math.IsNaN(opts.Lower) || math.IsNaN(opts.Upper) ||
			math.IsInf(opts.Lower, 0) || math.IsInf(opts.Upper, 0) ||
			!(opts.Lower < opts.Upper) {
			return rollback(fmt.Errorf("engine: goal seek bracket must satisfy lower < upper"))
		}
		fl, err := g(opts.Lower)
		if err != nil {
			return rollback(err)
		}
		if math.IsNaN(fl) {
			return rollback(ErrGoalSeekNoRoot)
		}
		if math.Abs(fl) <= tol {
			return commitRoot(opts.Lower)
		}
		fr, err := g(opts.Upper)
		if err != nil {
			return rollback(err)
		}
		if math.IsNaN(fr) {
			return rollback(ErrGoalSeekNoRoot)
		}
		if math.Abs(fr) <= tol {
			return commitRoot(opts.Upper)
		}
		if (fl < 0) == (fr < 0) {
			return rollback(ErrGoalSeekNoRoot)
		}
		a, b, fa, fb = opts.Lower, opts.Upper, fl, fr
		bracketed = true
	} else if !math.IsNaN(fa) {
		// Find a sign change by expanding around x0 in both directions.
		step := opts.InitialStep
		if step <= 0 || math.IsNaN(step) || math.IsInf(step, 0) {
			step = math.Max(1, math.Abs(x0)*0.1)
		}
		a = x0
		for i := 0; i < maxExpansions; i++ {
			cand := x0 + step
			if i%2 == 1 {
				cand = x0 - step
			}
			fc, err := g(cand)
			if err != nil {
				return rollback(err)
			}
			if !math.IsNaN(fc) {
				if math.Abs(fc) <= tol {
					return commitRoot(cand)
				}
				if (fa < 0) != (fc < 0) {
					b, fb = cand, fc
					bracketed = true
					break
				}
			}
			if i%2 == 1 {
				step *= 2
			}
			if step > 1e15 {
				break
			}
		}
	}
	if !bracketed {
		return rollback(ErrGoalSeekNoRoot)
	}

	var root float64
	var ok bool
	switch opts.Method {
	case GoalSeekBisection:
		root, ok, err = bisectionRoot(a, b, fa, fb, tol, maxIter, g)
	default:
		root, ok, err = brentRoot(a, b, fa, fb, tol, maxIter, g)
	}
	if err != nil {
		return rollback(err)
	}
	if !ok {
		return rollback(ErrGoalSeekNoRoot)
	}
	return commitRoot(root)
}

// bisectionRoot finds a root of f inside the bracket [a,b] where fa and fb
// have opposite signs using midpoint bisection. ok is false if the iteration
// limit is exhausted or an evaluation is non-numeric.
func bisectionRoot(a, b, fa, fb, tol float64, maxIter int, f func(float64) (float64, error)) (float64, bool, error) {
	if fa == 0 {
		return a, true, nil
	}
	if fb == 0 {
		return b, true, nil
	}
	if (fa < 0) == (fb < 0) {
		return 0, false, nil
	}
	for i := 0; i < maxIter; i++ {
		mid := a + (b-a)/2
		fm, err := f(mid)
		if err != nil {
			return 0, false, err
		}
		if math.IsNaN(fm) {
			return 0, false, nil
		}
		if fm == 0 || math.Abs(fm) <= tol {
			return mid, true, nil
		}
		if (fa < 0) != (fm < 0) {
			b, fb = mid, fm
		} else {
			a, fa = mid, fm
		}
		if math.Abs(b-a) <= tol {
			return mid, true, nil
		}
	}
	if math.Abs(fb) <= tol*10 {
		return b, true, nil
	}
	return 0, false, nil
}

// brentRoot finds a root of f inside the bracket [a,b] where fa and fb have
// opposite signs. ok is false if the iteration limit is exhausted.
func brentRoot(a, b, fa, fb, tol float64, maxIter int, f func(float64) (float64, error)) (float64, bool, error) {
	if fa == 0 {
		return a, true, nil
	}
	if fb == 0 {
		return b, true, nil
	}
	if (fa < 0) == (fb < 0) {
		return 0, false, nil
	}
	if math.Abs(fa) < math.Abs(fb) {
		a, b = b, a
		fa, fb = fb, fa
	}
	c, fc := a, fa
	d := b - a
	mflag := true
	for i := 0; i < maxIter; i++ {
		var s float64
		if fa != fc && fb != fc {
			s = a*fb*fc/((fa-fb)*(fa-fc)) + b*fa*fc/((fb-fa)*(fb-fc)) + c*fa*fb/((fc-fa)*(fc-fb))
		} else {
			s = b - fb*(b-a)/(fb-fa)
		}
		lo := math.Min((3*a+b)/4, b)
		hi := math.Max((3*a+b)/4, b)
		cond := s < lo || s > hi ||
			(mflag && math.Abs(s-b) >= math.Abs(b-c)/2) ||
			(!mflag && math.Abs(s-b) >= math.Abs(c-d)/2) ||
			(mflag && math.Abs(b-c) < tol) ||
			(!mflag && math.Abs(c-d) < tol)
		if cond {
			s = (a + b) / 2
			mflag = true
		} else {
			mflag = false
		}
		fs, err := f(s)
		if err != nil {
			return 0, false, err
		}
		if math.IsNaN(fs) {
			// Treat a non-numeric evaluation as a bisection step.
			s = (a + b) / 2
			fs, err = f(s)
			if err != nil {
				return 0, false, err
			}
			if math.IsNaN(fs) {
				s = (a + b) / 2
				mflag = true
			}
		}
		d = c
		c, fc = b, fb
		if (fa < 0) != (fs < 0) {
			b, fb = s, fs
		} else {
			a, fa = s, fs
		}
		if math.Abs(fa) < math.Abs(fb) {
			a, b = b, a
			fa, fb = fb, fa
		}
		if fb == 0 || math.Abs(fb) <= tol || math.Abs(b-a) <= tol {
			return b, true, nil
		}
	}
	if !math.IsNaN(fb) && math.Abs(fb) <= tol*10 {
		return b, true, nil
	}
	return 0, false, nil
}
