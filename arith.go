package decimal

import (
	"math"
	"math/big"
)

// Add returns d + e, exactly. Addition never loses precision: operands are
// aligned to the larger of the two scales (which only ever pads with exact
// trailing zeros) before the coefficients are summed.
func (d Decimal) Add(e Decimal) Decimal {
	scale := maxInt32(d.scale, e.scale)
	if a, b, ok := alignSmall(d, e); ok {
		if sum, ok := addSmall(a, b); ok {
			return Decimal{small: sum, scale: scale}
		}
	}
	a := d.rescaleUpTo(scale)
	b := e.rescaleUpTo(scale)
	return fromBig(new(big.Int).Add(a.coefficient(), b.coefficient()), scale)
}

// Sub returns d - e, exactly, by the same reasoning as Add.
func (d Decimal) Sub(e Decimal) Decimal {
	scale := maxInt32(d.scale, e.scale)
	if a, b, ok := alignSmall(d, e); ok {
		if diff, ok := addSmall(a, -b); ok {
			return Decimal{small: diff, scale: scale}
		}
	}
	a := d.rescaleUpTo(scale)
	b := e.rescaleUpTo(scale)
	return fromBig(new(big.Int).Sub(a.coefficient(), b.coefficient()), scale)
}

// Mul returns d * e, exactly. Multiplication of fixed-point values is always
// exact in this representation (coefficients multiply, scales add), so Mul
// takes no rounding mode and returns no error.
//
// The result's scale is not limited to the 1,000,000 digits that Parse and
// Rescale accept. Mul panics if the scale does not fit in an int32, instead of
// wrapping around to a wrong value. Reaching that takes thousands of
// factors at the maximum scale (or repeated squaring); Rescale intermediate
// results to keep the scale bounded.
func (d Decimal) Mul(e Decimal) Decimal {
	scale := int64(d.scale) + int64(e.scale)
	if scale > math.MaxInt32 {
		panic("decimal: Mul result scale overflows int32")
	}
	if d.coeff == nil && e.coeff == nil {
		if product, ok := mulSmall(d.small, e.small); ok {
			return Decimal{small: product, scale: int32(scale)}
		}
	}
	return fromBig(new(big.Int).Mul(d.coefficient(), e.coefficient()), int32(scale))
}

// Rescale returns d expressed at exactly newScale digits after the decimal
// point. Increasing the scale is always exact. Decreasing the scale rounds
// using mode, and returns ErrRoundingNecessary if mode is RoundUnnecessary
// and the discarded digits are non-zero. newScale must be >= 0, and mode must
// be valid even when no rounding is needed.
//
// This is the operation behind fixing a value to a currency's minor unit,
// e.g. rescaling a computed tax amount to 2 places before storing it as
// cents: total.Rescale(2, decimal.RoundHalfEven).
func (d Decimal) Rescale(newScale int32, mode RoundingMode) (Decimal, error) {
	if newScale < 0 || newScale > maxParseDigits {
		return Decimal{}, ErrScaleOutOfRange
	}
	if !mode.Valid() {
		return Decimal{}, ErrInvalidRoundingMode
	}
	if newScale >= d.scale {
		return d.rescaleUpTo(newScale), nil
	}

	diff := d.scale - newScale
	if d.coeff == nil {
		if q, ok, err := quoSmall(d.small, 1, -int64(diff), mode); err != nil {
			return Decimal{}, err
		} else if ok {
			return Decimal{small: q, scale: newScale}, nil
		}
	}
	divisor := exp10(diff)
	coeff := d.coefficient()
	neg := coeff.Sign() < 0

	abs := new(big.Int).Abs(coeff)
	q, r := new(big.Int).QuoRem(abs, divisor, new(big.Int))
	q, err := applyRounding(q, r, divisor, neg, mode)
	if err != nil {
		return Decimal{}, err
	}
	if neg && q.Sign() != 0 {
		q.Neg(q)
	}
	return fromBig(q, newScale), nil
}

// QuoScale divides d by e and returns a result truncated/rounded to exactly
// scale digits after the decimal point, using mode to resolve the remainder.
// This is the natural money-division primitive: you always state up front
// how many decimal places the answer must have, so a non-terminating
// quotient (e.g. splitting $100 three ways) can never silently produce a
// runaway-precision or truncated-without-warning result.
func (d Decimal) QuoScale(e Decimal, scale int32, mode RoundingMode) (Decimal, error) {
	if e.IsZero() {
		return Decimal{}, ErrDivisionByZero
	}
	if scale < 0 || scale > maxParseDigits {
		return Decimal{}, ErrScaleOutOfRange
	}

	if !mode.Valid() {
		return Decimal{}, ErrInvalidRoundingMode
	}

	if d.coeff == nil && e.coeff == nil {
		k := int64(scale) + int64(e.scale) - int64(d.scale)
		if q, ok, err := quoSmall(d.small, e.small, k, mode); err != nil {
			return Decimal{}, err
		} else if ok {
			return Decimal{small: q, scale: scale}, nil
		}
	}

	q, r, denominator := new(big.Int), new(big.Int), new(big.Int)
	neg := d.quoRem(e, scale, q, r, denominator)
	q, err := applyRounding(q, r, denominator, neg, mode)
	if err != nil {
		return Decimal{}, err
	}
	if neg && q.Sign() != 0 {
		q.Neg(q)
	}
	return fromBig(q, scale), nil
}

// quoRem sets q to |d/e| * 10^scale truncated to an integer, and r to the exact
// remainder over denominator. It reports whether d/e is negative. e must be
// non-zero and scale must be >= 0. The caller supplies q, r and denominator so
// that the compiler can keep the temporary ones off the heap.
func (d Decimal) quoRem(e Decimal, scale int32, q, r, denominator *big.Int) (neg bool) {
	// result_coeff / 10^scale ≈ (d.coeff / 10^d.scale) / (e.coeff / 10^e.scale)
	// => result_coeff = d.coeff * 10^(scale + e.scale) / (e.coeff * 10^d.scale)
	numExp := int64(scale) + int64(e.scale)
	numerator := new(big.Int).Mul(d.coefficient(), exp10FromInt64(numExp))
	denominator.Mul(e.coefficient(), exp10(d.scale))

	neg = (numerator.Sign() < 0) != (denominator.Sign() < 0)
	numerator.Abs(numerator)
	denominator.Abs(denominator)

	q.QuoRem(numerator, denominator, r)
	return neg
}

// QuoRem divides d by e as far as whole numbers go, and returns the integer
// quotient and the exact remainder, so that d == quo*e + rem. The quotient is
// truncated toward zero; the remainder has the sign of d and is smaller than e
// in magnitude: 7.5 divided by 2 is 3 with remainder 1.5, and -7.5 divided by
// 2 is -3 with remainder -1.5. No rounding is involved, so it takes no mode.
func (d Decimal) QuoRem(e Decimal) (quo, rem Decimal, err error) {
	if e.IsZero() {
		return Decimal{}, Decimal{}, ErrDivisionByZero
	}
	scale := maxInt32(d.scale, e.scale)
	if a, b, ok := alignSmall(d, e); ok {
		return Decimal{small: a / b}, Decimal{small: a % b, scale: scale}, nil
	}
	a := d.rescaleUpTo(scale)
	b := e.rescaleUpTo(scale)
	q, r := new(big.Int).QuoRem(a.coefficient(), b.coefficient(), new(big.Int))
	return fromBig(q, 0), fromBig(r, scale), nil
}

// MaxExactScale bounds how many fractional digits QuoExact will search
// through before giving up on a non-terminating division.
const MaxExactScale = 100

// QuoExact divides d by e and returns the mathematically exact result,
// failing with ErrInexact if the quotient does not terminate within
// MaxExactScale digits (e.g. 1/3 = 0.333... never terminates). Use this only
// when you specifically need to detect and reject inexact division, such as
// validating that a per-unit price divides a total evenly; for money
// calculations that must always produce an answer, use QuoScale instead.
func (d Decimal) QuoExact(e Decimal) (Decimal, error) {
	if e.IsZero() {
		return Decimal{}, ErrDivisionByZero
	}
	if d.IsZero() {
		return Decimal{}, nil
	}
	// e is non-zero (checked above) and scale only ever ranges over
	// [0, MaxExactScale], so the only way QuoScale can fail here is the
	// RoundUnnecessary remainder check; any other error would mean the
	// invariants above no longer hold.
	for scale := int32(0); scale <= MaxExactScale; scale++ {
		result, err := d.QuoScale(e, scale, RoundUnnecessary)
		if err == nil {
			return result, nil
		}
	}
	return Decimal{}, ErrInexact
}

// exp10FromInt64 is exp10 for a 64-bit exponent. n is always >= 0 here: it
// is scale+e.scale from quoRem, and both operands are always >= 0.
func exp10FromInt64(n int64) *big.Int {
	if n < int64(len(powersOf10)) {
		return powersOf10[n]
	}
	return new(big.Int).Exp(bigTen, big.NewInt(n), nil)
}
