package decimal

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"math/rand"
	"testing"
)

func TestQuoContextSmallQuotients(t *testing.T) {
	ctx := Context{Precision: 28, Rounding: RoundHalfEven}
	for _, tt := range []struct{ divisor, want string }{
		{"3e30", "3.333333333333333333333333333e-31"},
		{"3e50", "3.333333333333333333333333333e-51"},
		{"-3e50", "-3.333333333333333333333333333e-51"},
	} {
		got, err := MustParse("1").QuoContext(MustParse(tt.divisor), ctx)
		if err != nil || !got.Equal(MustParse(tt.want)) {
			t.Errorf("1/%s = %s, %v; want %s", tt.divisor, got, err, tt.want)
		}
	}

	_, err := MustParse("1").QuoContext(MustParse("3e50"), Context{Precision: 28, Rounding: RoundUnnecessary})
	if !errors.Is(err, ErrRoundingNecessary) {
		t.Errorf("1/3e50 with RoundUnnecessary: err = %v, want ErrRoundingNecessary", err)
	}
}

// 1.2500000000000000000001 is above the tie, however far out its last digit is.
func TestQuoContextNearTie(t *testing.T) {
	num, den := MustParse("12500000000000000000001"), MustParse("1e22")
	for _, tt := range []struct {
		mode RoundingMode
		want string
	}{
		{RoundHalfEven, "1.3"}, {RoundHalfDown, "1.3"}, {RoundDown, "1.2"},
	} {
		got, err := num.QuoContext(den, Context{Precision: 2, Rounding: tt.mode})
		if err != nil || !got.Equal(MustParse(tt.want)) {
			t.Errorf("%s: got %s, %v; want %s", tt.mode, got, err, tt.want)
		}
	}
}

func TestQuoContextPrecisionDoesNotWrap(t *testing.T) {
	_, err := MustParse("1").QuoContext(MustParse("3"), Context{Precision: math.MaxUint32 - 5})
	if !errors.Is(err, ErrScaleOutOfRange) {
		t.Fatalf("err = %v, want ErrScaleOutOfRange", err)
	}
}

func TestQuoContextZeroDividend(t *testing.T) {
	got, err := Zero().QuoContext(MustParse("3e999998"), Context{Precision: 28})
	if err != nil || got.String() != "0" {
		t.Fatalf("got %s, %v; want 0", got, err)
	}
}

// TestQuoContextAgainstBigRat checks QuoContext in every rounding mode, for
// quotients from about 1e-70 to 1e70, against the exact rational quotient.
func TestQuoContextAgainstBigRat(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	random := func() Decimal {
		c := new(big.Int).Rand(rng, exp10(int32(1+rng.Intn(40))))
		c.Add(c, big.NewInt(1))
		if rng.Intn(2) == 0 {
			c.Neg(c)
		}
		return NewFromBigInt(c, int32(rng.Intn(31)))
	}
	for i := 0; i < 10000; i++ {
		a, b := random(), random()
		prec := 1 + rng.Intn(30)
		mode := RoundingMode(rng.Intn(int(RoundUnnecessary) + 1))

		q := new(big.Rat).Quo(ratOf(a), ratOf(b))
		want, exact := roundRatSignificant(q, prec, mode)
		got, err := a.QuoContext(b, Context{Precision: uint32(prec), Rounding: mode})
		if mode == RoundUnnecessary && !exact {
			if !errors.Is(err, ErrRoundingNecessary) {
				t.Fatalf("%s / %s (p=%d, %s): err = %v, want ErrRoundingNecessary", a, b, prec, mode, err)
			}
			continue
		}
		if err != nil || ratOf(got).Cmp(want) != 0 {
			t.Fatalf("%s / %s (p=%d, %s) = %s, %v; want %s", a, b, prec, mode, got, err, want.RatString())
		}
	}
}

func ratOf(d Decimal) *big.Rat {
	return new(big.Rat).SetFrac(d.BigInt(), exp10(d.Scale()))
}

// roundRatSignificant rounds a non-zero q to prec significant digits without
// using any of the package's rounding code, and reports whether q was exact.
func roundRatSignificant(q *big.Rat, prec int, mode RoundingMode) (*big.Rat, bool) {
	ten := big.NewRat(10, 1)
	hi := new(big.Rat).SetInt(exp10(int32(prec)))
	lo := new(big.Rat).SetInt(exp10(int32(prec - 1)))
	abs, unit := new(big.Rat).Abs(q), big.NewRat(1, 1)
	for abs.Cmp(hi) >= 0 {
		abs.Quo(abs, ten)
		unit.Mul(unit, ten)
	}
	for abs.Cmp(lo) < 0 {
		abs.Mul(abs, ten)
		unit.Quo(unit, ten)
	}

	n := new(big.Int).Quo(abs.Num(), abs.Denom())
	frac := new(big.Rat).Sub(abs, new(big.Rat).SetInt(n))
	exact := frac.Sign() == 0
	half := frac.Cmp(big.NewRat(1, 2))
	up := false
	switch mode {
	case RoundHalfEven:
		up = half > 0 || half == 0 && n.Bit(0) == 1
	case RoundHalfUp:
		up = half >= 0
	case RoundHalfDown:
		up = half > 0
	case RoundUp:
		up = !exact
	case RoundCeiling:
		up = !exact && q.Sign() > 0
	case RoundFloor:
		up = !exact && q.Sign() < 0
	}
	if up {
		n.Add(n, big.NewInt(1))
	}
	result := new(big.Rat).SetInt(n)
	result.Mul(result, unit)
	if q.Sign() < 0 {
		result.Neg(result)
	}
	return result, exact
}

func TestParsePositiveExponentValues(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"1e3", "1000"}, {"-1.25e4", "-12500"}, {"0e5", "0"}, {"12e0", "12"}, {"1.5e1", "15"},
	} {
		if got := MustParse(tt.in).String(); got != tt.want {
			t.Errorf("Parse(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
	if got := MustParse("1e999999"); got.Scale() != 0 || got.BigInt().Cmp(exp10(999999)) != 0 {
		t.Error("Parse(1e999999) is not 10^999999 at scale 0")
	}
}

func TestMulPanicsOnScaleOverflow(t *testing.T) {
	d := MustParse("1e-1000000")
	for i := 0; i < 11; i++ {
		d = d.Mul(d)
	}
	if d.Scale() != 2_048_000_000 {
		t.Fatalf("Scale() = %d, want 2048000000", d.Scale())
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Mul did not panic when the scale overflowed int32")
		}
	}()
	d.Mul(d)
}

func TestUnmarshalJSONEscapes(t *testing.T) {
	var d Decimal
	if err := json.Unmarshal([]byte(`"1\u0032.5"`), &d); err != nil || d.String() != "12.5" {
		t.Fatalf("got %s, %v; want 12.5", d, err)
	}
	// Direct call: encoding/json would reject the bad escape by itself.
	if err := d.UnmarshalJSON([]byte(`"1\x2"`)); !errors.Is(err, ErrInvalidSyntax) {
		t.Fatalf("bad escape: err = %v, want ErrInvalidSyntax", err)
	}
	if d.String() != "12.5" {
		t.Fatalf("failed decode changed the value to %s", d)
	}
}
