package decimal_test

import (
	"testing"

	"github.com/movaltech/decimal"
)

// These benchmarks use ordinary amounts, which take the int64 fast paths and
// should not allocate, except in String, for its result, and in Pow.
// Run with: go test -bench=. -benchmem ./...

func BenchmarkAdd(b *testing.B) {
	x := decimal.MustParse("123456.789")
	y := decimal.MustParse("987.654321")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = x.Add(y)
	}
}

func BenchmarkMul(b *testing.B) {
	x := decimal.MustParse("123456.789")
	y := decimal.MustParse("987.654321")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = x.Mul(y)
	}
}

func BenchmarkQuoScale(b *testing.B) {
	x := decimal.MustParse("100.00")
	y := decimal.NewFromInt64(3)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = x.QuoScale(y, 2, decimal.RoundHalfEven)
	}
}

func BenchmarkParse(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = decimal.Parse("-123456.789012")
	}
}

// Guards against Parse expanding a large exponent digit by digit, which made
// this 8-byte input take over a second.
func BenchmarkParseLargeExponent(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = decimal.Parse("1e999999")
	}
}

func BenchmarkString(b *testing.B) {
	x := decimal.MustParse("-123456.789012")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = x.String()
	}
}

func BenchmarkPow(b *testing.B) {
	rate := decimal.MustParse("1.05")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = rate.Pow(12)
	}
}
