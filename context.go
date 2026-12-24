package decimal

import "math/big"

// Context bundles a significant-digit precision and a rounding mode. Where
// QuoScale and Rescale round to a fixed number of digits *after the point*
// (what you want for money, which has a fixed number of minor-unit digits),
// a Context rounds to a fixed number of *significant* digits (what you want
// for general numeric computation, e.g. interest-rate or scientific
// factors).
type Context struct {
	// Precision is the maximum number of significant digits a result may
	// have. Zero means unlimited precision (only explicit Rescale/QuoScale
	// calls ever round).
	Precision uint32
	Rounding  RoundingMode
}

// DefaultPrecision is the number of significant digits QuoContext uses when
// it is given a Context whose Precision is 0. Being a constant, it cannot be
// changed at run time by any package.
const DefaultPrecision = 28

// DefaultContext is a reasonable general-purpose default: 28 significant
// digits with banker's rounding.
//
// Deprecated: DefaultContext is a mutable package-level variable, so any
// package that assigns to it silently changes the behavior of every other
// package that reads it. Since v1.1.0 QuoContext no longer reads it. Use
// Context{Precision: DefaultPrecision, Rounding: RoundHalfEven} instead.
var DefaultContext = Context{Precision: DefaultPrecision, Rounding: RoundHalfEven}

// Round returns d rounded to c.Precision significant digits using
// c.Rounding. If d already fits within the precision, or the context is
// unlimited (Precision == 0), d is returned unchanged.
//
// Unlike Rescale, dropped digits are not limited to the fractional part: if
// the integer part alone has more digits than c.Precision (e.g. 123456 at
// Precision 3), the integer part is rounded too and re-padded with trailing
// zeros to preserve magnitude (123456 -> 123000).
func (c Context) Round(d Decimal) (Decimal, error) {
	if !c.Rounding.Valid() {
		return Decimal{}, ErrInvalidRoundingMode
	}
	if c.Precision == 0 {
		return d, nil
	}
	digits := d.numDigits()
	if digits <= int(c.Precision) {
		return d, nil
	}

	drop := digits - int(c.Precision)
	divisor := exp10(int32(drop))
	coeff := d.coefficient()
	neg := coeff.Sign() < 0

	abs := new(big.Int).Abs(coeff)
	q, r := new(big.Int).QuoRem(abs, divisor, new(big.Int))
	q, err := applyRounding(q, r, divisor, neg, c.Rounding)
	if err != nil {
		return Decimal{}, err
	}

	extra := int32(drop)
	// Rounding up an all-nines quotient carries into one extra digit (e.g.
	// 999 -> 1000); that carry digit is always an exact trailing zero, so
	// shifting it back out keeps the result at exactly c.Precision digits.
	if numDigits(q) > int(c.Precision) {
		q = new(big.Int).Quo(q, bigTen)
		extra++
	}
	if neg && q.Sign() != 0 {
		q.Neg(q)
	}

	newScale := d.scale - extra
	if newScale >= 0 {
		return fromBig(q, newScale), nil
	}
	// extra digits were dropped from the integer part itself: re-pad with
	// zeros to restore magnitude, at scale 0 (scale can never be negative).
	pad := exp10(-newScale)
	return fromBig(new(big.Int).Mul(q, pad), 0), nil
}

// QuoContext divides d by e and rounds the result to c.Precision significant
// digits using c.Rounding — the significant-digit counterpart to QuoScale's
// fixed decimal places.
//
// The result is correctly rounded: it is the exact quotient rounded once, for
// every mode and any magnitude of d and e. A division cannot have unlimited
// precision, so a Context with Precision 0 uses DefaultPrecision. It fails
// with ErrScaleOutOfRange if holding that many significant digits would need
// more than 1,000,000 digits after the decimal point.
func (d Decimal) QuoContext(e Decimal, c Context) (Decimal, error) {
	if e.IsZero() {
		return Decimal{}, ErrDivisionByZero
	}
	if !c.Rounding.Valid() {
		return Decimal{}, ErrInvalidRoundingMode
	}
	prec := c.Precision
	if prec == 0 {
		prec = DefaultPrecision
	}
	if d.IsZero() {
		return Decimal{}, nil
	}

	// |d/e| > 10^(mag-1), so at this scale the truncated quotient always has
	// at least prec+1 digits, however small d/e is.
	mag := int64(d.numDigits()) - int64(d.scale) -
		(int64(e.numDigits()) - int64(e.scale))
	scale := int64(prec) + 1 - mag
	if scale < 0 {
		scale = 0
	}
	if scale > maxParseDigits {
		return Decimal{}, ErrScaleOutOfRange
	}

	q, r := new(big.Int), new(big.Int)
	neg := d.quoRem(e, int32(scale), q, r, new(big.Int))
	// No fixed number of guard digits can tell an exact value or tie from one
	// with a non-zero digit further out. The remainder can: when it is
	// non-zero, a last digit of 0 or 5 is bumped by one ("sticky digit"), so
	// Round never mistakes the quotient for exact or for halfway.
	if r.Sign() != 0 && new(big.Int).Rem(q, big.NewInt(5)).Sign() == 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	intermediate := fromBig(q, int32(scale))
	return Context{Precision: prec, Rounding: c.Rounding}.Round(intermediate)
}
