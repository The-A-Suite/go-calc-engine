package formula

import (
	"encoding/binary"
	"math"
	mathrand "math/rand/v2"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// SetRandomSeed configures the deterministic stream source used by RAND and
// RANDBETWEEN. Each VM.Run reseeds a ChaCha8 stream from (seed, epoch, anchor).
func (vm *VM) SetRandomSeed(seed, epoch uint64) {
	vm.rngSeed = seed
	vm.rngEpoch = epoch
}

func splitMix64(z uint64) uint64 {
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func randomStreamKey(seed, epoch uint64, anchor cell.Coord) [32]byte {
	state := splitMix64(seed ^ epoch)
	state = splitMix64(state ^ uint64(anchor))
	var key [32]byte
	for i := 0; i < 4; i++ {
		state = splitMix64(state + 0x9e3779b97f4a7c15)
		binary.LittleEndian.PutUint64(key[i*8:], state)
	}
	return key
}

func (vm *VM) resetRandom() {
	anchor := cell.Coord(0)
	if c, ok := vm.currentCell(); ok {
		anchor = c
	}
	vm.rng = mathrand.New(mathrand.NewChaCha8(randomStreamKey(vm.rngSeed, vm.rngEpoch, anchor)))
}

func (vm *VM) resetVolatile() {
	if vm.volatileMemo != nil {
		clear(vm.volatileMemo)
	}
	vm.rng = nil
}

type volatileKey struct {
	prog *Program
	fn   uint16
	pc   int
	args uint64
}

func hashValues(vals ...cell.CellValue) uint64 {
	var h uint64 = 14695981039346656037
	mix := func(x uint64) {
		h ^= x
		h *= 1099511628211
	}
	for _, v := range vals {
		mix(uint64(v.Type))
		mix(uint64(v.Err))
		if v.Bool {
			mix(1)
		} else {
			mix(0)
		}
		mix(uint64(v.Handle))
		mix(math.Float64bits(v.Num))
	}
	return h
}

func (vm *VM) volatileEval(argsHash uint64, gen func() cell.CellValue) cell.CellValue {
	key := volatileKey{prog: vm.prog, fn: vm.callFunc, pc: vm.callPC, args: argsHash}
	if v, ok := vm.volatileMemo[key]; ok {
		return v
	}
	v := gen()
	if vm.volatileMemo == nil {
		vm.volatileMemo = make(map[volatileKey]cell.CellValue)
	}
	vm.volatileMemo[key] = v
	return v
}

func builtinRand(vm *VM, args []Value) cell.CellValue {
	return vm.volatileEval(0, func() cell.CellValue {
		if vm.rng == nil {
			vm.resetRandom()
		}
		return cell.NewNumber(vm.rng.Float64())
	})
}

func builtinRandBetween(vm *VM, args []Value) cell.CellValue {
	bottom, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	top, errv := vm.numOf(args[1])
	if errv != nil {
		return *errv
	}
	low := math.Ceil(bottom)
	high := math.Floor(top)
	if low > high || math.Abs(low) > 1<<53 || math.Abs(high) > 1<<53 {
		return cell.NewError(cell.ErrNum)
	}
	lo, hi := int64(low), int64(high)
	span := hi - lo + 1
	if span <= 0 {
		return cell.NewError(cell.ErrNum)
	}
	argsHash := hashValues(vm.scalar(args[0]), vm.scalar(args[1]))
	return vm.volatileEval(argsHash, func() cell.CellValue {
		if vm.rng == nil {
			vm.resetRandom()
		}
		return cell.NewNumber(float64(lo + vm.rng.Int64N(span)))
	})
}
