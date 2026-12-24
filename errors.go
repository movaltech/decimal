package decimal

import "errors"

var (
	// ErrDivisionByZero is returned by any division operation whose divisor is zero.
	ErrDivisionByZero = errors.New("decimal: division by zero")

	// ErrInvalidSyntax is returned by Parse when the input is not a well-formed
	// decimal literal (empty, illegal characters, more than one '.', etc).
	ErrInvalidSyntax = errors.New("decimal: invalid decimal syntax")

	// ErrExponentOutOfRange is returned by Parse when a scientific-notation
	// exponent would require expanding the coefficient beyond maxParseDigits
	// digits (e.g. "1e999999999"), which is rejected instead of attempting
	// the underlying allocation.
	ErrExponentOutOfRange = errors.New("decimal: exponent out of range")

	// ErrRoundingNecessary is returned when RoundUnnecessary is the active
	// rounding mode but the exact result cannot be represented at the
	// requested scale/precision, and by Allocate and AllocateEven when the amount is not a
	// whole number of minor units. It forces the caller to notice precision
	// loss instead of silently truncating a monetary value.
	ErrRoundingNecessary = errors.New("decimal: rounding necessary but RoundUnnecessary mode is set")

	// ErrInvalidRoundingMode is returned when a RoundingMode argument is not
	// one of the named constants, even if the operation would be exact.
	ErrInvalidRoundingMode = errors.New("decimal: invalid rounding mode")

	// ErrScaleOutOfRange is returned when a scale outside [0, maxParseDigits]
	// is supplied to an API that requires an in-range scale. The upper bound
	// exists for the same reason Parse bounds a scientific-notation exponent:
	// without it, a single Rescale/QuoScale call with an oversized scale
	// could force a multi-gigabyte allocation.
	ErrScaleOutOfRange = errors.New("decimal: scale must be between 0 and maxParseDigits")

	// ErrPrecisionOutOfRange is returned when a value has too many digits for
	// the requested conversion, e.g. MinorUnits on an amount whose count of
	// minor units does not fit in an int64.
	ErrPrecisionOutOfRange = errors.New("decimal: value has too many digits to fit in an int64")

	// ErrInexact is returned by QuoExact when the division does not terminate
	// within MaxExactScale digits (e.g. 1/3).
	ErrInexact = errors.New("decimal: division is not exact within the maximum supported scale")

	// ErrCurrencyMismatch is returned by Money operations that combine two
	// amounts denominated in different currencies.
	ErrCurrencyMismatch = errors.New("decimal: currency mismatch")

	// ErrInvalidWeights is returned by Money.Allocate when there are no
	// weights, one is negative, or they are all zero.
	ErrInvalidWeights = errors.New("decimal: weights must be non-negative and not all zero")

	// ErrUnknownCurrency is returned by NewMoneyStrict when the code is not an
	// active ISO 4217 currency with a minor unit.
	ErrUnknownCurrency = errors.New("decimal: unknown currency")
)
