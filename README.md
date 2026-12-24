# decimal

[![CI](https://github.com/movaltech/decimal/actions/workflows/ci.yml/badge.svg)](https://github.com/movaltech/decimal/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/movaltech/decimal.svg)](https://pkg.go.dev/github.com/movaltech/decimal)
[![Go Version](https://img.shields.io/github/go-mod/go-version/movaltech/decimal)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Exact, arbitrary-precision fixed-point decimal arithmetic for Go. Built for
money and any other value where binary floating-point rounding is not an
option.

```go
a := decimal.MustParse("0.1")
b := decimal.MustParse("0.2")
a.Add(b).String() // "0.3" — exact, not "0.30000000000000004"
```

## Overview

Go has no built-in decimal type. Anything that touches money — an order
total, an invoice line, a payout — either goes through `float64`, which
cannot represent most decimal fractions exactly and silently accumulates
rounding error, or through a hand-rolled integer-cents scheme that has to be
reinvented on every project.

`decimal` fills that gap with a single, dependency-free type: an integer
coefficient of any size and a scale, so every value is represented exactly, at
whatever precision it needs, and every arithmetic operation states up front how
rounding — if any — is resolved. Nothing in this package ever routes a value
through `float64`.

## Features

- **Exact arithmetic.** `Add`, `Sub`, and `Mul` never lose precision.
- **Explicit rounding, always.** Division requires you to say how many
  decimal places you want and how to resolve the remainder — there is no
  silent, implicit rounding anywhere in the API.
- **Arbitrary precision.** Backed by `math/big`, so precision is bounded by
  memory, not by a fixed number of bits.
- **Fast for ordinary amounts.** Values whose digits fit in an `int64` (18
  digits, whatever the scale) are computed without `math/big` and without
  allocating. Larger ones switch over by themselves, with identical results.
- **A rounding mode that fails on purpose.** `RoundUnnecessary` returns an
  error instead of a number when an operation would actually need to round,
  so precision bugs surface immediately instead of silently drifting.
- **Currency-aware `Money`.** Pairs an amount with an ISO 4217 currency code
  and refuses to combine mismatched currencies across `Add`, `Sub`, and
  `Cmp`; `Mul` scales an amount by a plain quantity (a unit price times a
  line-item quantity), `Neg` and `IsZero` round out the set, and
  `AllocateEven` splits a total into shares that always sum back to the
  original, distributing the leftover minor unit instead of dropping it, and
  `Allocate` does the same in proportion to any weights. `NewMoneyStrict`
  rejects unknown currency codes, and `LookupMinorDigits` gives the exact
  ISO 4217 minor unit of every active one.
- **Exact exponentiation.** `Pow` raises a `Decimal` to a non-negative
  integer power by exponentiating the coefficient and scaling the exponent —
  never rounding — which is what makes `(1 + rate).Pow(periods)` a safe way
  to compute compound interest across many periods.
- **Immutable.** Every method returns a new value. A `Decimal` is safe to
  copy, compare, and share across goroutines.
- **Safe serialization.** Implements `json.Marshaler`/`Unmarshaler`,
  `encoding.TextMarshaler`/`TextUnmarshaler`, and
  `database/sql/driver.Valuer`/`Scanner` — none of them convert through
  `float64`. `Scan` does accept a `float64` if that is what the driver hands
  over, but digits the driver already lost cannot be recovered.
- **Hardened against oversized scale.** Every API that accepts a scale —
  `Parse`'s scientific-notation exponent, `Rescale`, `QuoScale`, `Pow`, and
  the raw constructors (`New`, `NewFromBigInt`, `NewFromMinorUnits`) — bounds
  it against the same limit, so a pathological or mistaken value (e.g. an
  exponent designed to blow up memory, or a typo'd scale meant to be `2`)
  fails immediately instead of allocating a multi-gigabyte result the first
  time the value is formatted or rescaled. `Mul` stays exact, so its scale
  can grow past that limit; it panics rather than overflow.
- **Verified, not just tested.** 100% statement coverage, enforced in CI, and
  clean under the race detector. Property-based tests check `QuoScale` and
  `QuoContext` against `math/big.Rat` as an independent source of truth across
  thousands of random cases, and every operation is run both with and without
  the `int64` fast path to confirm that the results are the same. Five fuzz targets (`FuzzParse`, `FuzzRescale`,
  `FuzzQuoScale`, `FuzzPow`, `FuzzMoney`) cover every operation that takes
  untrusted text or an attacker-influenced scale/exponent, with a corpus of
  discovered cases committed under `testdata/fuzz/` so they run as regular
  tests, not just during an explicit fuzzing session.

## Installation

```
go get github.com/movaltech/decimal
```

Requires Go 1.21 or later.

## Quick start

`float64` doesn't fail on every input — which is exactly what makes it
dangerous to use for money: it looks fine until, on some input you didn't
hand-pick, it isn't. All three of these are ordinary line-item math, computed
with real `float64` variables (not literal constants, which Go's compiler
can fold at arbitrary precision and print misleadingly cleanly):

```go
var price, qty float64 = 2.32, 3
fmt.Println(price * qty) // 6.959999999999999 — not 6.96

d := decimal.MustParse("2.32").Mul(decimal.NewFromInt64(3))
fmt.Println(d) // 6.96 — exact
```

```go
var a, b float64 = 1.03, 0.42
fmt.Println(a - b) // 0.6100000000000001 — not 0.61

d := decimal.MustParse("1.03").Sub(decimal.MustParse("0.42"))
fmt.Println(d) // 0.61 — exact
```

```go
var total float64
for i := 0; i < 20; i++ {
    total += 29.99 // 20 invoice lines at the same price
}
fmt.Println(total) // 599.8000000000001 — not 599.80

sum := decimal.Zero()
for i := 0; i < 20; i++ {
    sum = sum.Add(decimal.MustParse("29.99"))
}
fmt.Println(sum) // 599.80 — exact, no matter how many lines
```

None of these are edge cases — they're ordinary arithmetic a billing system
runs constantly. The error doesn't announce itself with a crash; it just
sits in the trailing digits until a total doesn't reconcile and someone has
to go find out why.

Division works the same way, but the rounding decision is explicit instead
of implicit:

```go
price := decimal.MustParse("19.99")
qty := decimal.NewFromInt64(3)
total := price.Mul(qty) // exact: 59.97

// Division always requires an explicit number of decimal places and a
// rounding mode — there is no implicit, "silent" division.
perUnit, err := total.QuoScale(qty, 2, decimal.RoundHalfEven)
```

## Three ways to divide, on purpose

A single `Div` method would have to guess what you want, and guessing is
exactly what causes precision bugs. `decimal` gives you three explicit
options instead:

- **`QuoScale(divisor, scale, mode)`** — for money. You decide the exact
  number of decimal places the result must have; the remainder is resolved
  using `mode`.
- **`QuoContext(divisor, ctx)`** — for general numeric computation. Rounds to
  a fixed number of *significant* digits rather than a fixed number of
  decimal places, via a `Context{Precision, Rounding}`.
- **`QuoExact(divisor)`** — fails with `ErrInexact` if the division does not
  terminate within `MaxExactScale` digits, instead of rounding silently.
  Useful for asserting that a split is exact.

```go
one := decimal.NewFromInt64(1)
three := decimal.NewFromInt64(3)

one.QuoScale(three, 2, decimal.RoundHalfUp)   // "0.33"
one.QuoContext(three, decimal.Context{Precision: 28, Rounding: decimal.RoundHalfEven}) // 28 significant digits
one.QuoExact(three)                           // error: ErrInexact (1/3 never terminates)
```

When you want the leftover instead of more decimals, `QuoRem(divisor)` returns
the whole quotient and the exact remainder: `7.5` divided by `2` is `3` with
remainder `1.5`.

To drop trailing zeros without changing the value, use `TrimZeros`: `1.500`
becomes `1.5`.

## Rounding modes

`RoundHalfEven` (banker's rounding — the recommended default, since it does
not bias a long-running sum up or down), `RoundHalfUp`, `RoundHalfDown`,
`RoundUp`, `RoundDown`, `RoundCeiling`, `RoundFloor`, and
`RoundUnnecessary`, which fails instead of rounding at all — use it wherever
an inexact result should be treated as a bug, not a number. Any other
`RoundingMode` value fails with `ErrInvalidRoundingMode`; `Valid` checks one
that comes from configuration.

## Compound interest, exactly

Multiplication is always exact, so raising a value to an integer power is
too: `Pow` computes `d^n` by exponentiating the coefficient and multiplying
the scale, never touching `float64`.

```go
rate := decimal.MustParse("1.05") // 5% interest per period
compounded, err := rate.Pow(12)   // (1 + rate)^12
fmt.Println(compounded, err)      // 1.795856326022129150390625 <nil>
```

`Pow` fails with `ErrExponentOutOfRange` if the resulting scale would be
unreasonably large — the same guard `Parse` uses against a pathological
exponent.

## Money with a currency (`Money`)

```go
usd, _ := decimal.ParseMoney("100.00", "USD", decimal.RoundHalfEven)
eur, _ := decimal.ParseMoney("10.00", "EUR", decimal.RoundHalfEven)

_, err := usd.Add(eur) // ErrCurrencyMismatch — it will not convert currencies for you

shares, _ := usd.AllocateEven(3) // 33.34 / 33.33 / 33.33 — sums back to exactly 100.00
```

`AllocateEven` distributes the leftover minor unit instead of rounding each
share independently, which is the classic bug that leaves split totals not
summing back to the original amount. Shares are whole minor units and the
amount is never rounded for you: one with extra decimals (for example after
`Mul`) fails with `ErrRoundingNecessary`. Call `NewMoney` first to round it with
the mode you choose.

`Allocate` splits in proportion to weights instead, for example a discount over
invoice lines or a payment by percentages. The shares also sum back exactly:
leftover units go to the shares that lost the most to truncation.

```go
fee, _ := decimal.ParseMoney("100.00", "USD", decimal.RoundHalfEven)
parts, _ := fee.Allocate(decimal.NewFromInt64(1), decimal.NewFromInt64(2), decimal.NewFromInt64(3))
// 16.67 / 33.33 / 50.00
```

`Money` takes the number of decimal places for a currency from
`MinorDigitsFor`, which follows the official ISO 4217 list for every active
currency (2 for `USD`, 0 for `JPY` and `XAF`, 3 for `BHD`, 4 for `CLF`). For
a code that is not an active currency, such as a typo, it falls back to 2.
To reject those codes instead, use `NewMoneyStrict`, or check them with
`LookupMinorDigits`:

```go
_, err := decimal.NewMoneyStrict(amount, "USDD", decimal.RoundHalfEven) // ErrUnknownCurrency

digits, ok := decimal.LookupMinorDigits("XAF") // 0, true
digits, ok = decimal.LookupMinorDigits("USDD") // 0, false: not a currency
```

`Money` also carries `Mul`, `Cmp`, `Neg`, and `IsZero`, so a line item never
has to be unwrapped into a bare `Decimal` just to be scaled or compared:

```go
unitPrice, _ := decimal.ParseMoney("19.99", "USD", decimal.RoundHalfEven)
lineTotal := unitPrice.Mul(decimal.NewFromInt64(3)) // 59.97 USD

cmp, _ := lineTotal.Cmp(usd) // -1: 59.97 < 100.00 (ErrCurrencyMismatch across currencies)
refund := lineTotal.Neg()    // -59.97 USD, for a reversal or credit note
refund.IsZero()              // false
```

## Serialization without `float64`

```go
type Order struct {
    Total decimal.Decimal `json:"total"`
}
json.Marshal(Order{Total: decimal.MustParse("19.99")})
// {"total":"19.99"} — a quoted string, not a bare number, so nothing on the
// receiving end can decode it into a float64 by accident.
```

`Decimal` also implements `database/sql/driver.Valuer` and `sql.Scanner` —
pair it with a `NUMERIC`/`DECIMAL` column, never `FLOAT`/`DOUBLE`, or the
precision gap simply moves into the database — and
`encoding.TextMarshaler`/`TextUnmarshaler`, which covers everything that
isn't `encoding/json` (YAML, TOML, map keys).

> **Note:** `Decimal` must not be compared with `==` or used directly as a map
> key: `1.5` and `1.50` are equal but not `==`, and neither are two large
> values parsed separately. Use `Equal`/`Cmp` for comparisons, and
> `d.TrimZeros().String()` if you need a comparable key.

## What it deliberately does not do

- **No operator overloading.** Go doesn't allow it; use `.Add()`, `.Sub()`,
  `.Mul()`, and friends.
- **No currency conversion.** `Money` validates that currencies match; it
  will never guess an exchange rate for you.
- **No implicit float64 interop.** `Float64()` exists solely to interoperate
  with non-monetary APIs (plotting, metrics) and is documented as lossy —
  never use it on a money code path.
- **No transcendental math.** `Pow` only computes exact, non-negative integer
  powers; there is no `Sqrt`, `Ln`, or `Exp` — those would need an internal
  precision cutoff that conflicts with the "always exact" guarantee
  everywhere else in this package.

## Testing

```
go test -race -cover ./...
```

This includes property-based tests that check `QuoScale` (`property_test.go`)
and `QuoContext` (`regression_test.go`) against `math/big.Rat` — an independent
mathematical ground truth — across thousands of random cases, on top of the
classic hand-picked ones (`0.1 + 0.2`, `19.99 * 3`, splitting a total three
ways, banker's-rounding ties, and so on).

`small_test.go` runs every operation twice, with the `int64` fast path and with
`math/big` only, on values around each overflow limit, and requires identical
results. It also fails if an operation on ordinary amounts starts allocating.

`fuzz_test.go` targets every operation that takes untrusted text or a
caller-supplied scale/exponent: `FuzzParse` and `FuzzRescale` (the original
two), plus `FuzzQuoScale`, `FuzzPow`, and `FuzzMoney`. Each has run for
millions of executions with no crashes found, and the corpus of interesting
cases each run discovered is committed under `testdata/fuzz/`, so `go test`
replays it as ordinary subtests on every run — you don't need to run a fresh
fuzzing session to benefit from what previous ones found. To fuzz further
and grow that corpus:

```
go test -fuzz=FuzzMoney -fuzztime=60s .
```

CI runs `go vet`, the full race-enabled test suite with a 100%-coverage
gate, and a short (30s) smoke run of all five fuzz targets on every push and
pull request — see [`.github/workflows/ci.yml`](.github/workflows/ci.yml).

## Documentation

Full API reference: [pkg.go.dev/github.com/movaltech/decimal](https://pkg.go.dev/github.com/movaltech/decimal)

## Why this exists

This package was born out of a gap, not a preference: Go's standard library
has no fixed-point decimal type.
Anyone building a payments system, a ledger, or anything that bills a real
person ends up solving the same problem — exact representation, explicit
rounding, safe serialization — from scratch, or trusting `float64` and
hoping the rounding error stays small enough not to matter. It doesn't stay
small enough. This is the version of that solution meant to be shared,
rather than rewritten in every codebase that needs it.

## Contributing

Issues and pull requests are welcome. If you're changing rounding or parsing
behavior, please add a test case to `decimal_test.go` or `property_test.go`;
if you're touching anything that takes a scale, precision, or exponent
parameter, please also add a seed to the relevant fuzz target in
`fuzz_test.go`. Those are what this package's correctness and safety claims
actually rest on.

## License

MIT — see [LICENSE](LICENSE).
