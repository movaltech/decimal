// Package decimal implements exact, arbitrary-precision fixed-point decimal
// arithmetic for Go, aimed squarely at money and other values where
// float64's binary rounding is unacceptable.
//
// A Decimal is represented as coeff * 10^-scale, where coeff is an
// arbitrary-precision signed integer (an int64 while it fits, a *big.Int
// beyond that) and scale is the number of
// digits to the right of the decimal point. float64 is never used internally
// by any arithmetic path, so values such as 0.1 + 0.2 are exact.
//
// Decimal is immutable: every method returns a new value and never mutates
// the receiver or its arguments, so a Decimal is safe to copy, compare with
// Equal/Cmp, and share across goroutines.
package decimal

import (
	"cmp"
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

// Decimal is a fixed-point decimal number: coeff * 10^-scale.
//
// The zero value Decimal{} is a valid representation of 0 and is ready to
// use without further initialization.
//
// Decimal must not be compared with == or used as a map/set key: 1.5 and 1.50
// are numerically equal but not ==, and a value too large for an int64 holds a
// *big.Int, which == compares by pointer. Always use Equal or Cmp for numeric
// comparison; if you need a comparable key, use d.TrimZeros().String().
type Decimal struct {
	// The unscaled value, including sign, is small if coeff is nil and coeff
	// otherwise. Every constructor and operation uses small whenever the value
	// fits, which avoids allocating for ordinary amounts. small is never
	// math.MinInt64, so it can always be negated.
	coeff *big.Int
	small int64
	scale int32 // number of digits after the decimal point; always >= 0
}

// coefficient returns the unscaled integer value. The result may be shared
// with d, so callers must not modify it.
func (d Decimal) coefficient() *big.Int {
	if d.coeff == nil {
		return big.NewInt(d.small)
	}
	return d.coeff
}

var bigTen = big.NewInt(10)

// powersOf10 caches small powers of ten; exp10 falls back to big.Int.Exp for
// anything larger.
var powersOf10 = [...]*big.Int{
	big.NewInt(1), big.NewInt(10), big.NewInt(100), big.NewInt(1000),
	big.NewInt(10000), big.NewInt(100000), big.NewInt(1000000),
	big.NewInt(10000000), big.NewInt(100000000), big.NewInt(1000000000),
}

// maxParseDigits bounds the total number of decimal digits Parse will
// materialize when expanding an exponent into trailing zeros (e.g. "1e50").
// Without this bound, a short string like "1e999999999" could force an
// allocation and digit-by-digit scan of hundreds of megabytes — a
// denial-of-service vector given that Parse is the documented entry point
// for untrusted external text (user input, JSON, CSV).
const maxParseDigits = 1_000_000

// maxExponent bounds the magnitude of a scientific-notation exponent while
// it is being parsed. Any exponent beyond it would need an input of more
// than a trillion characters to stay within maxParseDigits, and keeping it
// far below int64's range means the scale arithmetic in Parse cannot
// overflow.
const maxExponent = 1 << 40

func exp10(n int32) *big.Int {
	if n >= 0 && int(n) < len(powersOf10) {
		return powersOf10[n]
	}
	return new(big.Int).Exp(bigTen, big.NewInt(int64(n)), nil)
}

// Zero is the additive identity, 0 at scale 0.
func Zero() Decimal { return Decimal{} }

// New returns unscaled * 10^-scale, e.g. New(1050, 2) is the exact value
// 10.50. A negative scale is a positive power of ten: New(123, -2) is 12300,
// stored at scale 0. New panics if scale is outside [-1,000,000, 1,000,000].
func New(unscaled int64, scale int32) Decimal {
	if scale >= 0 && scale <= maxParseDigits && unscaled != math.MinInt64 {
		return Decimal{small: unscaled, scale: scale}
	}
	return newOwned(big.NewInt(unscaled), scale)
}

// NewFromBigInt returns coeff * 10^-scale, taking ownership of a copy of
// coeff (the caller's big.Int is never mutated or retained). coeff must not be
// nil, and scale follows the same rules as in New.
func NewFromBigInt(coeff *big.Int, scale int32) Decimal {
	return newOwned(new(big.Int).Set(coeff), scale)
}

// NewFromInt64 returns the exact integer value i, at scale 0.
func NewFromInt64(i int64) Decimal { return New(i, 0) }

// newOwned returns coeff * 10^-scale, keeping (and possibly modifying) coeff.
// A negative scale is folded into the coefficient, since a Decimal's scale is
// never negative.
//
// It panics if the magnitude of scale exceeds maxParseDigits. New,
// NewFromBigInt, and NewFromMinorUnits have no error return, so an oversized
// scale can't be reported the way Rescale/QuoScale report ErrScaleOutOfRange;
// left unchecked, it would force a multi-gigabyte allocation, either here or
// the first time the value is formatted or rescaled (e.g.
// New(1, 2_000_000_000).String() would try to allocate a two-billion character
// string). A scale that large is never a legitimate value — it is always a
// caller bug — so this fails immediately and loudly instead.
func newOwned(coeff *big.Int, scale int32) Decimal {
	if scale > maxParseDigits || scale < -maxParseDigits {
		panic(fmt.Sprintf("decimal: scale %d is outside the supported range [-%d, %d]", scale, maxParseDigits, maxParseDigits))
	}
	if scale < 0 {
		coeff.Mul(coeff, exp10(-scale))
		scale = 0
	}
	return fromBig(coeff, scale)
}

// Parse converts a plain decimal literal such as "-12.340" or "3.1e4" into a
// Decimal, exactly: the string is parsed digit by digit into a big.Int
// coefficient and an integer scale, and float64 is never involved. This is
// the only correct way to get external decimal text (user input, JSON,
// CSV, a database column) into a Decimal — never round-trip through
// strconv.ParseFloat.
func Parse(s string) (Decimal, error) {
	if s == "" {
		return Decimal{}, ErrInvalidSyntax
	}

	neg := false
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		neg = true
		s = s[1:]
	}
	if s == "" {
		return Decimal{}, ErrInvalidSyntax
	}

	mantissa := s
	exp := int64(0)
	if i := indexExponent(s); i >= 0 {
		mantissa = s[:i]
		expStr := s[i+1:]
		if expStr == "" {
			return Decimal{}, ErrInvalidSyntax
		}
		e, err := parseSignedInt(expStr)
		if err != nil {
			return Decimal{}, err
		}
		exp = e
	}

	intPart := mantissa
	fracPart := ""
	if i := strings.IndexByte(mantissa, '.'); i >= 0 {
		intPart = mantissa[:i]
		fracPart = mantissa[i+1:]
		if strings.IndexByte(fracPart, '.') >= 0 {
			return Decimal{}, ErrInvalidSyntax
		}
	}
	if intPart == "" && fracPart == "" {
		return Decimal{}, ErrInvalidSyntax
	}
	if !isDigits(intPart) || !isDigits(fracPart) {
		return Decimal{}, ErrInvalidSyntax
	}

	// numDigits is never zero here: the check above already rejects the only
	// case (intPart and fracPart both empty) that could produce it.
	numDigits := int64(len(intPart)) + int64(len(fracPart))
	scale := int64(len(fracPart)) - exp
	padLen := int64(0)
	if scale < 0 {
		// Negative effective scale (e.g. "1e3") means trailing zeros:
		// grow the coefficient instead, keeping scale at 0. Bounded so a
		// tiny input like "1e999999999" cannot force a multi-gigabyte
		// allocation (and the CPU cost of parsing it) — see ErrExponentOutOfRange.
		padLen = -scale
		if padLen > maxParseDigits || numDigits+padLen > maxParseDigits {
			return Decimal{}, ErrExponentOutOfRange
		}
		scale = 0
	}
	// Bounds a large positive scale (e.g. from "1e-999999999") the same way
	// the padding branch above bounds a large negative one: an unbounded
	// scale here doesn't allocate anything yet, but it silently produces a
	// Decimal whose later String()/MarshalJSON call must materialize a
	// scale-sized string (gigabytes, for a dozen input bytes).
	if scale > maxParseDigits {
		return Decimal{}, ErrExponentOutOfRange
	}

	if numDigits <= maxSmallExp {
		v := parseSmall(parseSmall(0, intPart), fracPart)
		if neg {
			v = -v
		}
		if v, ok := shiftSmall(v, padLen); ok {
			return Decimal{small: v, scale: int32(scale)}, nil
		}
	}

	digits := intPart + fracPart
	// digits is non-empty and, by construction, made up only of the ASCII
	// digits isDigits validated above, so SetString cannot fail here.
	coeff, _ := new(big.Int).SetString(digits, 10)
	if padLen > 0 {
		// Multiplying by a power of ten is far cheaper than appending zeros
		// to digits and parsing them: for "1e999999" the latter turned 8
		// bytes of untrusted input into over a second of CPU time.
		coeff.Mul(coeff, exp10(int32(padLen)))
	}
	if neg {
		coeff.Neg(coeff)
	}
	return fromBig(coeff, int32(scale)), nil
}

// MustParse is like Parse but panics on error. Intended for tests and
// package-level literals where the input is a compile-time constant known
// to be valid, e.g. var fee = decimal.MustParse("2.50").
func MustParse(s string) Decimal {
	d, err := Parse(s)
	if err != nil {
		panic("decimal: MustParse(" + s + "): " + err.Error())
	}
	return d
}

// indexExponent returns the index of the first 'e' or 'E' in s, or -1.
func indexExponent(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == 'e' || s[i] == 'E' {
			return i
		}
	}
	return -1
}

// parseSmall appends the digits of s to v. The caller ensures that s is all
// digits and that the result fits.
func parseSmall(v int64, s string) int64 {
	for i := 0; i < len(s); i++ {
		v = v*10 + int64(s[i]-'0')
	}
	return v
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// parseSignedInt is only ever called by Parse with a non-empty exponent
// string, but the length check is folded into the sign test below (rather
// than a separate leading guard) so indexing s[0] can never go out of range
// even if that guarantee ever changes.
func parseSignedInt(s string) (int64, error) {
	neg := false
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" || !isDigits(s) {
		return 0, ErrInvalidSyntax
	}
	var v int64
	for _, c := range s {
		v = v*10 + int64(c-'0')
		// Without this bound the accumulator silently wraps around int64:
		// "1e18446744073709551616" used to parse as 1, and an exponent of
		// -9223372036854775808 made Parse panic. No exponent this large can
		// ever yield an in-range value (see maxParseDigits), so it is
		// rejected as soon as it is exceeded, long before any overflow.
		if v > maxExponent {
			return 0, ErrExponentOutOfRange
		}
	}
	if neg {
		v = -v
	}
	return v, nil
}

// Scale returns the number of digits to the right of the decimal point.
func (d Decimal) Scale() int32 { return d.scale }

// Sign returns -1, 0, or 1 depending on the sign of d.
func (d Decimal) Sign() int {
	if d.coeff == nil {
		return cmp.Compare(d.small, 0)
	}
	return d.coeff.Sign()
}

// IsZero reports whether d is exactly zero (at any scale).
func (d Decimal) IsZero() bool { return d.Sign() == 0 }

// Neg returns -d.
func (d Decimal) Neg() Decimal {
	if d.coeff == nil {
		return Decimal{small: -d.small, scale: d.scale}
	}
	return fromBig(new(big.Int).Neg(d.coeff), d.scale)
}

// Abs returns |d|.
func (d Decimal) Abs() Decimal {
	if d.Sign() < 0 {
		return d.Neg()
	}
	return d
}

// TrimZeros returns d without trailing zeros after the decimal point: 1.500
// becomes 1.5, 2.00 becomes 2 and 0.00 becomes 0. The value never changes, and
// zeros before the decimal point stay (100 is still 100).
//
// Numerically equal values have the same TrimZeros().String(), which makes it
// a suitable map key.
func (d Decimal) TrimZeros() Decimal {
	if d.IsZero() {
		return Decimal{}
	}
	if d.coeff == nil {
		for d.scale > 0 && d.small%10 == 0 {
			d.small /= 10
			d.scale--
		}
		return d
	}

	// 10^n divides coeff only if 2^n does, which bounds the zeros to look for.
	// Removing them in powers of two takes a logarithmic number of divisions,
	// so a value with a million zeros stays cheap.
	limit := min(uint(d.scale), d.coeff.TrailingZeroBits())
	coeff, scale := d.coeff, d.scale
	for n := 1 << bits.Len(limit) >> 1; n > 0; n >>= 1 {
		if n > int(scale) {
			continue
		}
		if q, r := new(big.Int).QuoRem(coeff, exp10(int32(n)), new(big.Int)); r.Sign() == 0 {
			coeff, scale = q, scale-int32(n)
		}
	}
	return fromBig(coeff, scale)
}

// Cmp compares d and e numerically (independent of their individual scales:
// 1.50 and 1.5 compare equal) and returns -1, 0, or 1.
func (d Decimal) Cmp(e Decimal) int {
	if a, b, ok := alignSmall(d, e); ok {
		return cmp.Compare(a, b)
	}
	// Different signs decide without aligning, which can be expensive.
	if s, t := d.Sign(), e.Sign(); s != t {
		return cmp.Compare(s, t)
	}
	scale := maxInt32(d.scale, e.scale)
	a := d.rescaleUpTo(scale)
	b := e.rescaleUpTo(scale)
	return a.coefficient().Cmp(b.coefficient())
}

// Equal reports whether d and e are numerically equal, regardless of scale.
func (d Decimal) Equal(e Decimal) bool { return d.Cmp(e) == 0 }

// GreaterThan reports whether d > e.
func (d Decimal) GreaterThan(e Decimal) bool { return d.Cmp(e) > 0 }

// GreaterThanOrEqual reports whether d >= e.
func (d Decimal) GreaterThanOrEqual(e Decimal) bool { return d.Cmp(e) >= 0 }

// LessThan reports whether d < e.
func (d Decimal) LessThan(e Decimal) bool { return d.Cmp(e) < 0 }

// LessThanOrEqual reports whether d <= e.
func (d Decimal) LessThanOrEqual(e Decimal) bool { return d.Cmp(e) <= 0 }

// IsPositive reports whether d > 0.
func (d Decimal) IsPositive() bool { return d.Sign() > 0 }

// IsNegative reports whether d < 0.
func (d Decimal) IsNegative() bool { return d.Sign() < 0 }

func maxInt32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

// rescaleUpTo multiplies the coefficient so the scale becomes newScale. It
// is only valid when newScale >= d.scale, in which case the operation is
// always exact (no rounding, ever).
func (d Decimal) rescaleUpTo(newScale int32) Decimal {
	if newScale <= d.scale {
		return d
	}
	if d.coeff == nil {
		if v, ok := shiftSmall(d.small, int64(newScale)-int64(d.scale)); ok {
			return Decimal{small: v, scale: newScale}
		}
	}
	factor := exp10(newScale - d.scale)
	return fromBig(new(big.Int).Mul(d.coefficient(), factor), newScale)
}

// String renders d in plain fixed-point notation, e.g. "-12.340". It never
// uses scientific notation, so it round-trips through Parse exactly and is
// safe to store as text (JSON, CSV, a VARCHAR column) without any loss. The
// one exception is a value whose scale exceeds 1,000,000, which only repeated
// Mul can produce and which Parse rejects.
func (d Decimal) String() string {
	var buf [48]byte // enough for most values, to allocate only the result
	return string(d.appendText(buf[:0]))
}

// appendText appends d.String() to b.
func (d Decimal) appendText(b []byte) []byte {
	var buf [20]byte
	digits := buf[:0]
	if d.coeff == nil {
		digits = strconv.AppendUint(digits, absSmall(d.small), 10)
	} else {
		digits = new(big.Int).Abs(d.coeff).Append(digits, 10)
	}

	if d.Sign() < 0 {
		b = append(b, '-')
	}
	point := len(digits) - int(d.scale) // digits before the decimal point
	if d.scale == 0 {
		return append(b, digits...)
	}
	if point > 0 {
		b = append(b, digits[:point]...)
		b = append(b, '.')
		return append(b, digits[point:]...)
	}
	b = slices.Grow(b, int(d.scale)+2)
	b = append(b, '0', '.')
	for ; point < 0; point++ {
		b = append(b, '0')
	}
	return append(b, digits...)
}

// numDigits returns the number of decimal digits in |d's coefficient|,
// treating 0 as having 1 digit.
func (d Decimal) numDigits() int {
	if d.coeff != nil {
		return numDigits(d.coeff)
	}
	n := 1
	for v := d.small / 10; v != 0; v /= 10 {
		n++
	}
	return n
}

// numDigits returns the number of decimal digits in |coeff|, treating 0 as
// having 1 digit.
func numDigits(coeff *big.Int) int {
	// big.Int has no direct digit-count API cheaper than formatting for
	// arbitrary size; this is only called on rounding paths, not hot loops.
	return len(new(big.Int).Abs(coeff).Text(10))
}
