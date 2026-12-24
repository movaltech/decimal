# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [1.4.0] - 2026-12-24

**Check your code before upgrading** if it does any of the following:

- calls `AllocateEven` on amounts that were not rounded first, for example
  after `Mul`: it now returns an error instead of rounding;
- passes a negative scale to `New`, `NewFromBigInt` or `NewFromMinorUnits`: the
  result is different;
- matches `ErrRoundingNecessary` to detect an invalid rounding mode.

### Added
- `Decimal.QuoRem`, the integer quotient and exact remainder of a division.
- `Decimal.TrimZeros`, which removes trailing zeros after the decimal point
  without changing the value.
- `Money.Allocate`, which splits an amount in proportion to any weights with
  shares that sum back exactly, and `ErrInvalidWeights`.
- `NewMoneyStrict`, which fails with the new `ErrUnknownCurrency` for a code
  that is not an active ISO 4217 currency, instead of assuming 2 digits.
- `RoundingMode.Valid` and `ErrInvalidRoundingMode`.

### Changed
- Values whose unscaled digits fit in an int64 no longer use `math/big`, so
  arithmetic, comparison and parsing of ordinary amounts do not allocate.
  Results are identical, and larger values still have arbitrary precision. A
  `Decimal` now takes 24 bytes instead of 16 on 64-bit platforms, but no longer
  points to a separate allocation for those values.
- `Money.AllocateEven` no longer rounds. If the amount has more decimals than
  its currency, it fails with an error matching `ErrRoundingNecessary`; before,
  splitting `1.005 USD` silently gave shares adding up to `1.00`, and
  `0.00012345 BTC` gave `0.00`. Call `NewMoney` first to round explicitly.
- `New`, `NewFromBigInt` and `NewFromMinorUnits` treat a negative scale as a
  power of ten: `New(123, -2)` is `12300`. It used to be `123`. A scale below
  -1,000,000 panics, like one above 1,000,000.
- An invalid `RoundingMode` always fails with `ErrInvalidRoundingMode`. It used
  to fail with `ErrRoundingNecessary`, and only if the result was inexact.
- `Cmp` no longer aligns the operands when their signs differ.
- `go.mod` now declares `go 1.21` instead of `go 1.26`. The code needs nothing
  newer, and the test suite passes on Go 1.21.

### Fixed
- `QuoContext` now returns the correctly rounded quotient in every case. It
  used a fixed number of guard digits after the decimal point, so:
  - small quotients lost significant digits or became zero with no error:
    `1/3e30` at precision 28 had only 8 significant digits, and `1/3e50` was
    `0`, even with `RoundUnnecessary`;
  - a quotient just above a tie could round as if it were the tie;
  - a `Precision` close to the `uint32` maximum wrapped around and returned a
    low-precision result. It now fails with `ErrScaleOutOfRange`.

  A zero dividend now returns `0` at scale 0 instead of a long run of zeros.
- `Parse` no longer spends over a second of CPU on a short input with a large
  positive exponent such as `"1e999999"`, which was reachable from untrusted
  input (JSON, `Scan`, `UnmarshalText`). Accepted inputs and results are
  unchanged.
- `Mul` now panics if the resulting scale overflows an int32. It used to wrap
  around to a negative scale, giving a wrong value whose `String` panicked.
- `UnmarshalJSON` now decodes JSON escapes in strings, so `"1\u0032.5"` is
  read as `12.5` instead of being rejected.

### Documentation
- The suggested map key is now `d.TrimZeros().String()`. `d.String()` differs
  for equal values with different scales, such as `1.5` and `1.50`.
- `Money` no longer claims that `Amount` always has the currency's scale.
- `Scan` and `UnmarshalJSON` document that NULL/null becomes 0.

## [1.2.0] - 2026-12-11

### Fixed
- `MinorDigitsFor` now returns the ISO 4217 number of minor-unit digits for
  every active currency. Before, it knew only ten exceptions and returned 2
  for these 16 currencies:
  - 0 digits: `BIF`, `DJF`, `GNF`, `KMF`, `PYG`, `RWF`, `UGX`, `UYI`, `VUV`,
    `XAF`, `XOF`, `XPF`
  - 3 digits: `IQD`, `LYD`
  - 4 digits: `CLF`, `UYW`

  **Check your amounts if you use any of these currencies.** `NewMoney`,
  `ParseMoney` and `AllocateEven` now round to the correct number of
  decimal places: `ParseMoney("1500.50", "XAF", RoundHalfEven)` was
  `1500.50 XAF` and is now `1500 XAF`; `ParseMoney("10.5", "IQD", ...)` was
  `10.50 IQD` and is now `10.500 IQD`. Results for every other currency are
  unchanged.

### Unchanged
- Codes that are not active ISO 4217 currencies with a minor unit (typos,
  lower-case codes, `XAU`, `XXX`) still fall back to 2 digits. Use
  `LookupMinorDigits` to reject them.

## [1.1.0] - 2026-12-11

### Added
- `LookupMinorDigits(currency string) (int32, bool)` returns the ISO 4217
  number of minor-unit digits for every active currency code, and `false`
  for unknown or mistyped codes instead of guessing. Its table is generated
  from the official ISO 4217 list (published 2026-09-17).
- `DefaultPrecision`, a constant (28) for the precision `QuoContext` applies
  when it is given a `Context` whose `Precision` is 0.

### Changed
- `QuoContext` no longer reads the `DefaultContext` variable when
  `Precision` is 0; it uses the `DefaultPrecision` constant. Only code that
  assigned a new value to `DefaultContext` sees a difference: that assignment
  no longer changes how other packages divide.
- `go.mod` now declares `go 1.26` instead of `go 1.26.5`, so consumers are
  no longer forced onto a specific patch release. Tested with Go 1.26.0.

### Deprecated
- `DefaultContext`. It is a mutable package-level variable; use
  `Context{Precision: DefaultPrecision, Rounding: RoundHalfEven}` instead.

### Documentation
- `MinorDigitsFor` now documents that it returns 2 for any code outside its
  short list of exceptions, including mistyped codes and some real
  currencies whose ISO 4217 minor unit differs (for example `XAF`, `PYG`,
  `IQD`). Its behavior is unchanged.

## [1.0.1] - 2026-11-19

### Fixed
- `Parse` no longer mis-parses or panics on scientific-notation exponents
  beyond the int64 range. The exponent accumulator used to wrap around
  silently, so `"1e18446744073709551616"` parsed as `1`, and
  `"1e-9223372036854775808"` panicked with a negative `strings.Repeat`
  count. Any exponent above 2^40 in magnitude now fails with
  `ErrExponentOutOfRange`, which is reachable from untrusted input
  (JSON, `Scan`, `UnmarshalText`).
- `ErrPrecisionOutOfRange` now says what it actually reports: a value with
  too many digits to fit in an int64 (returned by `MinorUnits` and
  `Money.AllocateEven`). Its old message, "precision must be >= 0", described
  a case that cannot happen, because `Context.Precision` is unsigned. The
  error variable is unchanged, so `errors.Is` checks keep working.

### Changed
- A `.gitattributes` file forces LF line endings, so `gofmt` and the tests
  give the same result on Windows checkouts as on Linux.

## [1.0.0] - 2026-09-14

### Changed
- Module path is now `github.com/movaltech/decimal`. No API changes from
  0.1.2.

## [0.1.3] - 2026-09-13

### Deprecated
- The previous module path was deprecated in favor of
  `github.com/movaltech/decimal`.

## [0.1.2] - 2026-09-08

### Fixed
- `Rescale` and `QuoScale` now reject a scale above `maxParseDigits`,
  matching the lower-bound check they already had. Previously, a single call
  with an oversized scale (e.g. `Rescale(math.MaxInt32, ...)`) would try to
  materialize a multi-gigabyte power of ten instead of returning
  `ErrScaleOutOfRange`.
- `New`, `NewFromBigInt`, and `NewFromMinorUnits` now panic if given a scale
  above `maxParseDigits`, for the same reason — left unchecked, the
  oversized scale wouldn't fail at construction, only later, as an
  out-of-memory allocation the first time the value was formatted or
  rescaled (`String()` in particular pads to the full scale with literal
  zero characters).
- `Pow` now also bounds the resulting coefficient's digit count, not just
  the resulting scale. The scale check alone (`d.Scale() * n`) never
  triggers for an integer base (`d.Scale() == 0`), so `NewFromInt64(2).Pow(n)`
  had no upper bound on `n` at all.

### Added
- `FuzzQuoScale`, `FuzzPow`, and `FuzzMoney` — fuzz targets alongside the
  existing `FuzzParse`/`FuzzRescale`, covering the rest of the surface that
  takes untrusted text or a caller-supplied scale/exponent. Each ran for
  millions of executions during development with no crashes found.
- A corpus of discovered fuzz cases for all five targets, committed under
  `testdata/fuzz/`, so `go test` replays them as ordinary subtests instead
  of only benefiting from a fresh, from-scratch fuzzing session.
- A GitHub Actions CI workflow (`.github/workflows/ci.yml`) that runs on
  every push and pull request: `gofmt`, `go vet`, a build, the full
  race-enabled test suite with a 100%-statement-coverage gate, a
  benchmark compile-check, and a 30-second smoke run of each fuzz target.

## [0.1.1] - 2026-09-07

### Added
- `Money.Mul(qty Decimal) Money` — scales a Money amount by a plain quantity,
  e.g. a unit price times a line-item quantity.
- `Money.Cmp(n Money) (int, error)` — compares two Money values, returning
  `ErrCurrencyMismatch` if the currencies differ.
- `Money.Neg() Money` — negates a Money amount, keeping its currency.
  Useful for reversals, refunds, and credit notes.
- `Money.IsZero() bool` — reports whether a Money amount is exactly zero.
- `Decimal.Pow(n uint) (Decimal, error)` — exact integer exponentiation,
  computed by repeated squaring on the underlying coefficient. Enables
  compound-interest and annuity calculations (e.g. `(1 + rate).Pow(periods)`)
  without accumulating rounding error across periods. Fails with
  `ErrExponentOutOfRange` if the resulting scale would be unreasonably large.
- Benchmarks for `Add`, `Mul`, `QuoScale`, `Parse`, `String`, and `Pow`.
- Runnable examples for `Parse`, `Decimal.Add`, `Decimal.Pow`,
  `Money.AllocateEven`, and `Money.Mul`.

## [0.1.0] - 2026-09-06

### Added
- Immutable `Decimal` type (`coeff *big.Int` + `scale int32`), with the zero
  value representing `0` and ready to use without initialization.
- Constructors: `Zero`, `New`, `NewFromBigInt`, `NewFromInt64`,
  `Parse`/`MustParse`, `NewFromMinorUnits`.
- `Parse`, hardened against pathological input: bounds exponent expansion
  (`maxParseDigits`) so a literal like `"1e999999999"` is rejected instead of
  attempting the underlying allocation.
- Accessors and predicates: `Scale`, `Sign`, `IsZero`, `IsPositive`,
  `IsNegative`.
- `Neg`, `Abs`.
- Scale-independent comparison: `Cmp`, `Equal`, `GreaterThan(OrEqual)`,
  `LessThan(OrEqual)`.
- Exact arithmetic: `Add`, `Sub`, `Mul`.
- `Rescale(newScale, mode)` with eight rounding modes: `RoundHalfEven`,
  `RoundHalfUp`, `RoundHalfDown`, `RoundUp`, `RoundDown`, `RoundCeiling`,
  `RoundFloor`, `RoundUnnecessary` (fails instead of rounding silently).
- Three explicit division paths: `QuoScale` (fixed decimal places, for
  money), `QuoContext` (significant digits via `Context`/`DefaultContext`),
  `QuoExact` (fails with `ErrInexact` if the quotient doesn't terminate
  within `MaxExactScale`).
- Conversions: `MinorUnits`, `Int64`, `BigInt`, `Float64`.
- `Money`: `NewMoney`, `ParseMoney`, `Add`, `Sub`, `AllocateEven`, `String`.
- `MinorDigitsFor`, backed by an ISO 4217 minor-unit digits table.
- `float64`-free serialization: `MarshalJSON`/`UnmarshalJSON` (as a quoted
  string), `MarshalText`/`UnmarshalText`, `driver.Valuer`/`sql.Scanner`.
- Sentinel errors: `ErrDivisionByZero`, `ErrInvalidSyntax`,
  `ErrExponentOutOfRange`, `ErrRoundingNecessary`, `ErrScaleOutOfRange`,
  `ErrPrecisionOutOfRange`, `ErrInexact`, `ErrCurrencyMismatch`.
- Full unit test suite, a property-based test checked against
  `math/big.Rat`, and fuzz targets for `Parse` and `Rescale`.

[1.4.0]: https://github.com/movaltech/decimal/compare/v1.2.0...v1.4.0
[1.2.0]: https://github.com/movaltech/decimal/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/movaltech/decimal/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/movaltech/decimal/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/movaltech/decimal/compare/v0.1.3...v1.0.0
[0.1.3]: https://github.com/movaltech/decimal/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/movaltech/decimal/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/movaltech/decimal/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/movaltech/decimal/releases/tag/v0.1.0
