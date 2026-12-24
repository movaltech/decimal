package decimal

import (
	"errors"
	"fmt"
	"slices"
)

// MinorDigitsFor returns the ISO 4217 number of minor-unit digits for a
// currency code (e.g. 2 for "USD", 0 for "JPY" and "XAF", 3 for "BHD",
// 4 for "CLF"). NewMoney, ParseMoney, Allocate and AllocateEven
// use it.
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
// error rather than a silently wrong number.
//
// NewMoney and ParseMoney round Amount to the currency's standard minor-unit
// digits, but Money does not enforce that afterwards: Mul keeps every digit of
// the product, and the fields are exported, so a Money built or modified
// directly holds whatever it is given. Currency is not validated either; use
// NewMoneyStrict to reject unknown codes.
type Money struct {
	Amount   Decimal
	Currency string
}

// NewMoney builds a Money value, rounding amount to the currency's standard
// minor-unit digits using mode. A code that is not an active ISO 4217 currency
// is accepted and gets 2 digits; use NewMoneyStrict to reject it instead.
func NewMoney(amount Decimal, currency string, mode RoundingMode) (Money, error) {
	rescaled, err := amount.Rescale(MinorDigitsFor(currency), mode)
	if err != nil {
		return Money{}, err
	}
	return Money{Amount: rescaled, Currency: currency}, nil
}

// NewMoneyStrict is NewMoney for codes that must be real currencies: it fails
// with ErrUnknownCurrency if LookupMinorDigits does not recognize currency
// (e.g. "USDD", "usd", "XAU"), instead of falling back to 2 digits.
func NewMoneyStrict(amount Decimal, currency string, mode RoundingMode) (Money, error) {
	if _, ok := LookupMinorDigits(currency); !ok {
		return Money{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, currency)
	}
	return NewMoney(amount, currency, mode)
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
//
// Shares are whole minor units, so m must be one too: AllocateEven never
// rounds, and fails with an error matching ErrRoundingNecessary if the amount
// needs more than MinorDigitsFor(m.Currency) decimal places. This can happen
// after Mul, or with a code outside ISO 4217 (e.g. "BTC"), which gets 2
// digits. Call NewMoney first to round with the mode you choose.
//
// It fails with ErrPrecisionOutOfRange if the amount in minor units does not
// fit in an int64.
func (m Money) AllocateEven(n int) ([]Money, error) {
	if n <= 0 {
		return nil, fmt.Errorf("decimal: AllocateEven requires n > 0, got %d", n)
	}
	digits := MinorDigitsFor(m.Currency)
	totalMinor, err := m.Amount.MinorUnits(digits, RoundUnnecessary)
	if errors.Is(err, ErrRoundingNecessary) {
		return nil, fmt.Errorf("decimal: AllocateEven: %s amount has more than %d decimal places: %w", m.Currency, digits, err)
	}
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

// Allocate splits m into one share per weight, in proportion to the weights,
// so that the shares sum back to exactly m. Weights are relative: 70 and 30
// split like 0.7 and 0.3. Use it to spread a discount over invoice lines or
// divide a payment by percentages.
//
// Each share is first truncated to whole minor units. The units left over go,
// one each, to the shares that lost the largest fraction, and to the earlier
// share on a tie (the largest remainder method). Every share is therefore less
// than one minor unit away from its exact proportion, and a zero weight always
// gets zero. With equal weights the result is the same as AllocateEven's.
//
// It fails with ErrInvalidWeights if there are no weights, one is negative or
// all are zero. Like AllocateEven, it never rounds m, and fails with an error
// matching ErrRoundingNecessary if the amount is not a whole number of minor
// units; unlike it, the amount may be of any size.
func (m Money) Allocate(weights ...Decimal) ([]Money, error) {
	sum := Zero()
	for _, w := range weights {
		if w.IsNegative() {
			return nil, ErrInvalidWeights
		}
		sum = sum.Add(w)
	}
	if sum.IsZero() {
		return nil, ErrInvalidWeights
	}

	digits := MinorDigitsFor(m.Currency)
	amount, err := m.Amount.Rescale(digits, RoundUnnecessary)
	if err != nil {
		return nil, fmt.Errorf("decimal: Allocate: %s amount has more than %d decimal places: %w", m.Currency, digits, err)
	}
	total := amount.Abs() // in minor units
	total.scale = 0

	units := make([]Decimal, len(weights))
	lost := make([]Decimal, len(weights))
	order := make([]int, len(weights))
	left := total
	for i, w := range weights {
		// sum is not zero, so QuoRem cannot fail.
		units[i], lost[i], _ = total.Mul(w).QuoRem(sum)
		left = left.Sub(units[i])
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return lost[j].Cmp(lost[i]) })
	// left is the sum of the lost fractions, each below one unit, so it is
	// smaller than the number of shares that lost something.
	one := NewFromInt64(1)
	for _, i := range order {
		if left.IsZero() {
			break
		}
		units[i] = units[i].Add(one)
		left = left.Sub(one)
	}

	shares := make([]Money, len(weights))
	for i, u := range units {
		if amount.IsNegative() {
			u = u.Neg()
		}
		u.scale = digits
		shares[i] = Money{Amount: u, Currency: m.Currency}
	}
	return shares, nil
}

// String renders m as "amount CUR", e.g. "10.50 USD".
func (m Money) String() string {
	return m.Amount.String() + " " + m.Currency
}
