package decimal

import (
	"cmp"
	"math"
	"math/big"
	"math/bits"
)

// This file holds the int64 fast paths. They are an optimization only: each
// one either returns exactly what the big.Int code would, or reports that it
// cannot, and the caller falls back to big.Int.

// maxSmallExp is the largest n for which 10^n fits in an int64.
const maxSmallExp = 18

var smallPowersOf10 = [maxSmallExp + 1]int64{
	1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9,
	1e10, 1e11, 1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18,
}

// fromBig returns c * 10^-scale, keeping c only if it does not fit in the
// small representation. scale must be >= 0.
func fromBig(c *big.Int, scale int32) Decimal {
	if c.IsInt64() {
		if v := c.Int64(); v != math.MinInt64 {
			return Decimal{small: v, scale: scale}
		}
	}
	return Decimal{coeff: c, scale: scale}
}

// absSmall returns |v|. v is never math.MinInt64 (see Decimal).
func absSmall(v int64) uint64 {
	if v < 0 {
		return uint64(-v)
	}
	return uint64(v)
}

// mulSmall returns a*b, and false if it does not fit.
func mulSmall(a, b int64) (int64, bool) {
	hi, lo := bits.Mul64(absSmall(a), absSmall(b))
	if hi != 0 || lo > math.MaxInt64 {
		return 0, false
	}
	return a * b, true
}

// addSmall returns a+b, and false if it does not fit.
func addSmall(a, b int64) (int64, bool) {
	s := a + b
	if (a > 0 && b > 0 && s < 0) || (a < 0 && b < 0 && (s >= 0 || s == math.MinInt64)) {
		return 0, false
	}
	return s, true
}

// alignSmall returns the coefficients of d and e at the larger of their
// scales, and false if either does not fit.
func alignSmall(d, e Decimal) (a, b int64, ok bool) {
	if d.coeff != nil || e.coeff != nil {
		return 0, 0, false
	}
	if d.scale == e.scale {
		return d.small, e.small, true
	}
	if d.scale < e.scale {
		a, ok = shiftSmall(d.small, int64(e.scale)-int64(d.scale))
		return a, e.small, ok
	}
	b, ok = shiftSmall(e.small, int64(d.scale)-int64(e.scale))
	return d.small, b, ok
}

// shiftSmall returns v * 10^n for n >= 0, and false if it does not fit.
func shiftSmall(v, n int64) (int64, bool) {
	if n > maxSmallExp {
		return 0, false
	}
	return mulSmall(v, smallPowersOf10[n])
}

// quoSmall returns a/b * 10^k rounded to an integer with mode, and false if
// the computation does not fit. b must not be zero.
func quoSmall(a, b, k int64, mode RoundingMode) (int64, bool, error) {
	if k > maxSmallExp || k < -maxSmallExp {
		return 0, false, nil
	}
	hi, lo, div := uint64(0), absSmall(a), absSmall(b)
	if k >= 0 {
		hi, lo = bits.Mul64(lo, uint64(smallPowersOf10[k]))
	} else {
		var over uint64
		if over, div = bits.Mul64(div, uint64(smallPowersOf10[-k])); over != 0 {
			return 0, false, nil
		}
	}
	if hi >= div {
		return 0, false, nil
	}
	q, r := bits.Div64(hi, lo, div)
	if q >= math.MaxInt64 { // leaves room for rounding up
		return 0, false, nil
	}
	neg := (a < 0) != (b < 0)
	if r != 0 {
		if mode == RoundUnnecessary {
			return 0, true, ErrRoundingNecessary
		}
		// r against div-r compares 2*r with div without overflowing.
		if roundsUp(mode, neg, q&1 == 1, cmp.Compare(r, div-r)) {
			q++
		}
	}
	if neg {
		return -int64(q), true, nil
	}
	return int64(q), true, nil
}
