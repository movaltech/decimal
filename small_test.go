package decimal

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"strings"
	"testing"
)

// viaBig returns d in the *big.Int representation, which disables every int64
// fast path for it.
func viaBig(d Decimal) Decimal {
	return Decimal{coeff: d.BigInt(), scale: d.scale}
}

// TestFastPathsMatchBigInt runs every operation twice, with the int64 fast
// paths and with math/big only, on operands chosen to sit on both sides of
// each overflow limit. Both must agree on value, scale and error.
func TestFastPathsMatchBigInt(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	edges := []int64{0, 1, 2, 5, 9, 10, 25, 50, math.MaxInt64, math.MaxInt64 - 1, math.MinInt64, math.MinInt64 + 1, math.MaxInt64 / 2, math.MaxInt64/2 + 1, math.MaxUint32, 1e18, 5e17}
	random := func() Decimal {
		var v int64
		switch rng.Intn(3) {
		case 0:
			v = edges[rng.Intn(len(edges))]
		case 1:
			v = smallPowersOf10[rng.Intn(19)] + rng.Int63n(5) - 2
		default:
			v = rng.Int63() >> rng.Intn(63)
		}
		if rng.Intn(2) == 0 && v != math.MinInt64 {
			v = -v
		}
		scale := int32(rng.Intn(6))
		if rng.Intn(4) == 0 {
			scale = int32(rng.Intn(45))
		}
		return New(v, scale)
	}

	for i := 0; i < 60000; i++ {
		d, e := random(), random()
		scale := int32(rng.Intn(25))
		mode := RoundingMode(rng.Intn(int(RoundUnnecessary) + 1))
		prec := uint32(rng.Intn(22))

		run := func(d, e Decimal) (out []string) {
			add := func(name string, r Decimal, err error) {
				if (r.coeff == nil) != (r.coefficient().IsInt64() && r.coefficient().Int64() != math.MinInt64) && r.coeff != d.coeff {
					t.Fatalf("%s(%s, %s) = %s is not in its canonical representation", name, d, e, r)
				}
				out = append(out, fmt.Sprintf("%s = %s, %v", name, r, err))
			}
			add("Add", d.Add(e), nil)
			add("Sub", d.Sub(e), nil)
			add("Mul", d.Mul(e), nil)
			add("Neg", d.Neg(), nil)
			add("Abs", d.Abs(), nil)
			add("TrimZeros", d.TrimZeros(), nil)
			r, err := d.Rescale(scale, mode)
			add("Rescale", r, err)
			r, err = d.QuoScale(e, scale, mode)
			add("QuoScale", r, err)
			r, err = Context{Precision: prec, Rounding: mode}.Round(d)
			add("Round", r, err)
			r, err = d.QuoContext(e, Context{Precision: prec, Rounding: mode})
			add("QuoContext", r, err)
			q, r, err := d.QuoRem(e)
			add("QuoRem quo", q, err)
			add("QuoRem rem", r, err)
			r, err = Parse(d.String())
			add("Parse", r, err)
			return append(out, fmt.Sprint("Cmp/Sign ", d.Cmp(e), d.Sign(), d.IsZero()))
		}
		fast, slow := run(d, e), run(viaBig(d), viaBig(e))
		for j := range fast {
			if fast[j] != slow[j] {
				t.Fatalf("d=%s e=%s scale=%d mode=%s prec=%d:\n int64:  %s\n big.Int: %s", d, e, scale, mode, prec, fast[j], slow[j])
			}
		}
	}
}

func TestInt64LimitsRoundTrip(t *testing.T) {
	for _, s := range []string{
		"9223372036854775807", "9223372036854775808", "-9223372036854775807",
		"-9223372036854775808", "-9223372036854775809", "999999999999999999",
		"1000000000000000000", "-0.9223372036854775808",
	} {
		if got := MustParse(s).String(); got != s {
			t.Errorf("Parse(%q).String() = %s", s, got)
		}
		if got := MustParse(s).Neg().Neg().String(); got != s {
			t.Errorf("Parse(%q).Neg().Neg() = %s", s, got)
		}
	}
	if v, exact := NewFromInt64(math.MinInt64).Int64(); v != math.MinInt64 || !exact {
		t.Errorf("MinInt64 round trip = %d, %v", v, exact)
	}
}

// Ordinary amounts must not allocate: that is the point of the fast paths.
func TestOrdinaryAmountsDoNotAllocate(t *testing.T) {
	x, y := MustParse("123456.789"), MustParse("987.654321")
	for name, f := range map[string]func(){
		"Add":       func() { x.Add(y) },
		"Sub":       func() { x.Sub(y) },
		"Mul":       func() { x.Mul(y) },
		"Cmp":       func() { x.Cmp(y) },
		"Rescale":   func() { _, _ = x.Rescale(2, RoundHalfEven) },
		"QuoScale":  func() { _, _ = x.QuoScale(y, 2, RoundHalfEven) },
		"QuoRem":    func() { _, _, _ = x.QuoRem(y) },
		"TrimZeros": func() { x.TrimZeros() },
		"Parse":     func() { _, _ = Parse("-123456.789012") },
	} {
		if n := testing.AllocsPerRun(100, f); n != 0 {
			t.Errorf("%s: %v allocations, want 0", name, n)
		}
	}
}

func TestQuoRem(t *testing.T) {
	for _, tt := range []struct{ d, e, quo, rem string }{
		{"7.5", "2", "3", "1.5"},
		{"-7.5", "2", "-3", "-1.5"},
		{"7.5", "-2", "-3", "1.5"},
		{"1", "0.3", "3", "0.1"},
		{"1", "3", "0", "1"},
		{"6.00", "2", "3", "0.00"},
		{"100000000000000000000.5", "3", "33333333333333333333", "1.5"},
	} {
		quo, rem, err := MustParse(tt.d).QuoRem(MustParse(tt.e))
		if err != nil || quo.String() != tt.quo || rem.String() != tt.rem {
			t.Errorf("%s QuoRem %s = %s, %s, %v; want %s, %s", tt.d, tt.e, quo, rem, err, tt.quo, tt.rem)
		}
	}
	if _, _, err := MustParse("1").QuoRem(MustParse("0.00")); !errors.Is(err, ErrDivisionByZero) {
		t.Errorf("err = %v, want ErrDivisionByZero", err)
	}
}

func TestTrimZeros(t *testing.T) {
	big30 := "1" + strings.Repeat("0", 30)
	for _, tt := range []struct{ in, want string }{
		{"1.500", "1.5"}, {"-2.00", "-2"}, {"0.000", "0"}, {"100", "100"},
		{"100.0", "100"}, {"1.05", "1.05"}, {"0.10", "0.1"},
		{big30 + ".00", big30},
		{big30 + ".0010", big30 + ".001"},
		{"-12345678901234567890.1200000", "-12345678901234567890.12"},
		{"12345678901234567890.123", "12345678901234567890.123"},
	} {
		if got := MustParse(tt.in).TrimZeros().String(); got != tt.want {
			t.Errorf("%s.TrimZeros() = %s, want %s", tt.in, got, tt.want)
		}
	}
	for zeros := int32(0); zeros < 70; zeros++ {
		c := new(big.Int).Mul(big.NewInt(1<<40), exp10(zeros)) // more factors of 2 than of 10
		if got := NewFromBigInt(c, 65).TrimZeros(); got.Scale() != max(0, 65-zeros) {
			t.Errorf("%d zeros: scale %d, want %d", zeros, got.Scale(), max(0, 65-zeros))
		}
	}
}

func TestAllocate(t *testing.T) {
	for _, tt := range []struct{ amount, currency, weights, want string }{
		{"100.00", "USD", "1 2 3", "[16.67 USD 33.33 USD 50.00 USD]"},
		{"-100.00", "USD", "1 2 3", "[-16.67 USD -33.33 USD -50.00 USD]"},
		{"100.00", "USD", "0.7 0.3", "[70.00 USD 30.00 USD]"},
		{"0.05", "USD", "1 0 1", "[0.03 USD 0.00 USD 0.02 USD]"},
		{"0.00", "USD", "1 2", "[0.00 USD 0.00 USD]"},
		{"5", "JPY", "50 50", "[3 JPY 2 JPY]"},
		{"100.000", "USD", "1", "[100.00 USD]"},
		{"100000000000000000000.01", "USD", "1 1", "[50000000000000000000.01 USD 50000000000000000000.00 USD]"},
	} {
		var weights []Decimal
		for _, w := range strings.Fields(tt.weights) {
			weights = append(weights, MustParse(w))
		}
		got, err := Money{Amount: MustParse(tt.amount), Currency: tt.currency}.Allocate(weights...)
		if err != nil || fmt.Sprint(got) != tt.want {
			t.Errorf("%s by %s = %v, %v; want %s", tt.amount, tt.weights, got, err, tt.want)
		}
	}
}

func TestAllocateErrors(t *testing.T) {
	m := Money{Amount: MustParse("1.00"), Currency: "USD"}
	for _, weights := range [][]Decimal{nil, {Zero(), Zero()}, {NewFromInt64(2), NewFromInt64(-1)}} {
		if _, err := m.Allocate(weights...); !errors.Is(err, ErrInvalidWeights) {
			t.Errorf("weights %v: err = %v, want ErrInvalidWeights", weights, err)
		}
	}
	m.Amount = MustParse("1.005")
	if _, err := m.Allocate(NewFromInt64(1)); !errors.Is(err, ErrRoundingNecessary) {
		t.Errorf("err = %v, want ErrRoundingNecessary", err)
	}
}

// The documented guarantees, on random input: shares sum to the total, each is
// less than one minor unit from its exact proportion, and equal weights match
// AllocateEven.
func TestAllocateProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	cent := MustParse("0.01")
	for i := 0; i < 5000; i++ {
		m := Money{Amount: New(rng.Int63n(2_000_000)-1_000_000, 2), Currency: "USD"}
		weights := make([]Decimal, 1+rng.Intn(8))
		equal := make([]Decimal, len(weights))
		sum := Zero()
		for j := range weights {
			weights[j] = New(rng.Int63n(1000), int32(rng.Intn(4)))
			equal[j] = MustParse("2.5")
			sum = sum.Add(weights[j])
		}
		if !sum.IsZero() {
			shares, err := m.Allocate(weights...)
			if err != nil {
				t.Fatal(err)
			}
			total := Zero()
			for j, s := range shares {
				total = total.Add(s.Amount)
				// |share - m*w/sum| < 0.01, multiplied through by sum.
				off := s.Amount.Mul(sum).Sub(m.Amount.Mul(weights[j])).Abs()
				if !off.LessThan(cent.Mul(sum)) || weights[j].IsZero() && !s.IsZero() {
					t.Fatalf("%s by %v: share %d is %s", m, weights, j, s)
				}
			}
			if !total.Equal(m.Amount) {
				t.Fatalf("%s by %v: shares %v sum to %s", m, weights, shares, total)
			}
		}
		even, err := m.AllocateEven(len(equal))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := m.Allocate(equal...); err != nil || fmt.Sprint(got) != fmt.Sprint(even) {
			t.Fatalf("%s: equal weights gave %v, %v; AllocateEven gave %v", m, got, err, even)
		}
	}
}
