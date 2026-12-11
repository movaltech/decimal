package decimal

import "fmt"

// MinorDigitsFor returns the ISO 4217 number of minor-unit digits for a
// currency code (e.g. 2 for "USD", 0 for "JPY" and "XAF", 3 for "BHD",
// 4 for "CLF"). NewMoney, ParseMoney and AllocateEven use it.
//
// For a code that is not an active ISO 4217 currency with a minor unit —
// a mistyped code such as "USDD", a lower-case code, or a code with no minor
// unit such as "XAU" — it returns 2. Use LookupMinorDigits to detect those
// codes instead of falling back to 2.
func MinorDigitsFor(currency string) int32 {
	if d, ok := LookupMinorDigits(currency); ok {
		return d
	}
	return 2
}

// LookupMinorDigits returns the ISO 4217 number of minor-unit digits for
// currency, and false if currency is not an active ISO 4217 code with a minor
// unit. Codes are matched exactly and must be upper case ("usd" is not
// recognized).
//
// Unlike MinorDigitsFor, it never falls back to 2: an unknown or mistyped
// code is reported instead.
//
//	digits, ok := decimal.LookupMinorDigits("USD") // 2, true
//	digits, ok = decimal.LookupMinorDigits("XAF")  // 0, true
//	digits, ok = decimal.LookupMinorDigits("USDD") // 0, false
func LookupMinorDigits(currency string) (int32, bool) {
	d, ok := iso4217MinorDigits[currency]
	return d, ok
}

// Money pairs a Decimal amount with an ISO 4217 currency code, so that
// mixing currencies is a compile-time-shaped but always runtime-checked
// error rather than a silently wrong number. Amount is always kept rescaled
// to the currency's standard minor-unit digits.
type Money struct {
	Amount   Decimal
	Currency string
}

// NewMoney builds a Money value, rounding amount to the currency's standard
// minor-unit digits using mode.
func NewMoney(amount Decimal, currency string, mode RoundingMode) (Money, error) {
	rescaled, err := amount.Rescale(MinorDigitsFor(currency), mode)
	if err != nil {
		return Money{}, err
	}
	return Money{Amount: rescaled, Currency: currency}, nil
}

// ParseMoney parses amount as a Decimal and builds a Money in one step.
func ParseMoney(amount, currency string, mode RoundingMode) (Money, error) {
	d, err := Parse(amount)
	if err != nil {
		return Money{}, err
	}
	return NewMoney(d, currency, mode)
}

// Add returns m + n. It fails with ErrCurrencyMismatch if the currencies
// differ — Money deliberately does not attempt currency conversion.
func (m Money) Add(n Money) (Money, error) {
	if m.Currency != n.Currency {
		return Money{}, ErrCurrencyMismatch
	}
	return Money{Amount: m.Amount.Add(n.Amount), Currency: m.Currency}, nil
}

// Sub returns m - n, subject to the same currency-matching rule as Add.
func (m Money) Sub(n Money) (Money, error) {
	if m.Currency != n.Currency {
		return Money{}, ErrCurrencyMismatch
	}
	return Money{Amount: m.Amount.Sub(n.Amount), Currency: m.Currency}, nil
}

// Mul returns m scaled by the plain (currency-less) factor qty, e.g. a unit
// price times a line-item quantity. The result keeps m's currency and is not
// re-rescaled to the currency's minor-unit digits — call NewMoney if you need
// that.
func (m Money) Mul(qty Decimal) Money {
	return Money{Amount: m.Amount.Mul(qty), Currency: m.Currency}
}

// Cmp compares m and n numerically, failing with ErrCurrencyMismatch if the
// currencies differ rather than silently comparing amounts in different
// currencies.
func (m Money) Cmp(n Money) (int, error) {
	if m.Currency != n.Currency {
		return 0, ErrCurrencyMismatch
	}
	return m.Amount.Cmp(n.Amount), nil
}

// Neg returns m with its amount negated, keeping the same currency. Useful
// for reversals, refunds, and credit notes.
func (m Money) Neg() Money {
	return Money{Amount: m.Amount.Neg(), Currency: m.Currency}
}

// IsZero reports whether m's amount is exactly zero.
func (m Money) IsZero() bool {
	return m.Amount.IsZero()
}

// AllocateEven splits m into n shares whose amounts sum back to exactly m,
// distributing the currency's smallest minor unit (e.g. the odd cent) to the
// first shares. This is the standard "split the bill" / "split a refund
// across invoice lines" algorithm — dividing evenly first and then
// distributing leftover minor units, rather than rounding each share
// independently, is what guarantees the shares reconstruct the original
// total exactly.
func (m Money) AllocateEven(n int) ([]Money, error) {
	if n <= 0 {
		return nil, fmt.Errorf("decimal: AllocateEven requires n > 0, got %d", n)
	}
	digits := MinorDigitsFor(m.Currency)
	totalMinor, err := m.Amount.MinorUnits(digits, RoundHalfEven)
	if err != nil {
		return nil, err
	}

	base := totalMinor / int64(n)
	remainder := totalMinor % int64(n)
	if remainder < 0 {
		remainder = -remainder
	}

	shares := make([]Money, n)
	for i := 0; i < n; i++ {
		units := base
		if int64(i) < remainder {
			if totalMinor < 0 {
				units--
			} else {
				units++
			}
		}
		shares[i] = Money{Amount: NewFromMinorUnits(units, digits), Currency: m.Currency}
	}
	return shares, nil
}

// String renders m as "amount CUR", e.g. "10.50 USD".
func (m Money) String() string {
	return m.Amount.String() + " " + m.Currency
}
