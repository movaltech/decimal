package decimal

import (
	"errors"
	"math"
	"math/big"
	"testing"
)

func TestAllocateEvenNeverRounds(t *testing.T) {
	for _, m := range []Money{
		{Amount: MustParse("1.005"), Currency: "USD"},
		{Amount: MustParse("-1.005"), Currency: "USD"},
		{Amount: MustParse("0.00012345"), Currency: "BTC"},
		{Amount: MustParse("10.5"), Currency: "JPY"},
		Money{Amount: MustParse("0.33"), Currency: "USD"}.Mul(MustParse("0.5")),
	} {
		if shares, err := m.AllocateEven(2); !errors.Is(err, ErrRoundingNecessary) || shares != nil {
			t.Errorf("%s: got %v, %v; want ErrRoundingNecessary", m, shares, err)
		}
	}
}

// Extra trailing zeros lose nothing, so they must still be accepted.
func TestAllocateEvenAcceptsExactExtraScale(t *testing.T) {
	for _, amount := range []string{"100.0000", "-100.0000", "0.0000", "0.0100"} {
		m := Money{Amount: MustParse(amount), Currency: "USD"}
		shares, err := m.AllocateEven(3)
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		sum := Zero()
		for _, s := range shares {
			sum = sum.Add(s.Amount)
		}
		if !sum.Equal(m.Amount) {
			t.Errorf("%s: shares %v sum to %s", m, shares, sum)
		}
	}
}

func TestNegativeScaleIsPowerOfTen(t *testing.T) {
	src := big.NewInt(-7)
	for _, tt := range []struct {
		got  Decimal
		want string
	}{
		{New(123, -2), "12300"},
		{New(-123, -2), "-12300"},
		{New(0, -5), "0"},
		{New(1, -12), "1000000000000"},
		{NewFromBigInt(src, -3), "-7000"},
		{NewFromMinorUnits(5, -2), "500"},
	} {
		if tt.got.String() != tt.want || tt.got.Scale() != 0 {
			t.Errorf("got %s at scale %d, want %s at scale 0", tt.got, tt.got.Scale(), tt.want)
		}
	}
	if src.Int64() != -7 {
		t.Errorf("NewFromBigInt modified its argument: %s", src)
	}
	if got := New(1, -maxParseDigits); got.BigInt().Cmp(exp10(maxParseDigits)) != 0 {
		t.Error("New(1, -maxParseDigits) is not 10^maxParseDigits")
	}
}

func TestNewPanicsOnOversizedNegativeScale(t *testing.T) {
	for _, scale := range []int32{-maxParseDigits - 1, math.MinInt32} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("New(1, %d) did not panic", scale)
				}
			}()
			New(1, scale)
		}()
	}
}

func TestRoundingModeValid(t *testing.T) {
	for m := RoundHalfEven; m <= RoundUnnecessary; m++ {
		if !m.Valid() {
			t.Errorf("%s.Valid() = false", m)
		}
	}
	for _, m := range []RoundingMode{RoundUnnecessary + 1, 255} {
		if m.Valid() {
			t.Errorf("RoundingMode(%d).Valid() = true", m)
		}
	}
}

// An invalid mode is a caller bug, so it is reported even if the operation
// would not have needed to round.
func TestInvalidRoundingModeAlwaysRejected(t *testing.T) {
	const bad = RoundingMode(255)
	one, exact, inexact := MustParse("1"), MustParse("1.0"), MustParse("1.5")
	for name, f := range map[string]func() error{
		"Rescale inexact": func() error { _, err := inexact.Rescale(0, bad); return err },
		"Rescale exact":   func() error { _, err := exact.Rescale(0, bad); return err },
		"Rescale up":      func() error { _, err := one.Rescale(2, bad); return err },
		"QuoScale exact":  func() error { _, err := one.QuoScale(one, 0, bad); return err },
		"Round fits":      func() error { _, err := Context{Precision: 9, Rounding: bad}.Round(one); return err },
		"Round unlimited": func() error { _, err := Context{Rounding: bad}.Round(one); return err },
		"QuoContext":      func() error { _, err := one.QuoContext(one, Context{Rounding: bad}); return err },
		"QuoContext zero": func() error { _, err := Zero().QuoContext(one, Context{Rounding: bad}); return err },
		"MinorUnits":      func() error { _, err := one.MinorUnits(2, bad); return err },
		"NewMoney":        func() error { _, err := NewMoney(one, "USD", bad); return err },
		"ParseMoney":      func() error { _, err := ParseMoney("1", "USD", bad); return err },
	} {
		if err := f(); !errors.Is(err, ErrInvalidRoundingMode) {
			t.Errorf("%s: err = %v, want ErrInvalidRoundingMode", name, err)
		}
	}
}

func TestNewMoneyStrict(t *testing.T) {
	m, err := NewMoneyStrict(MustParse("1.2345"), "BHD", RoundHalfEven)
	if err != nil || m.String() != "1.234 BHD" {
		t.Fatalf("got %s, %v; want 1.234 BHD", m, err)
	}
	for _, code := range []string{"USDD", "usd", "", "XAU"} {
		if _, err := NewMoneyStrict(MustParse("1"), code, RoundHalfEven); !errors.Is(err, ErrUnknownCurrency) {
			t.Errorf("%q: err = %v, want ErrUnknownCurrency", code, err)
		}
	}
	if _, err := NewMoneyStrict(MustParse("1.005"), "USD", RoundUnnecessary); !errors.Is(err, ErrRoundingNecessary) {
		t.Errorf("err = %v, want ErrRoundingNecessary", err)
	}
}
