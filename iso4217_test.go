package decimal

import "testing"

func TestLookupMinorDigits(t *testing.T) {
	tests := []struct {
		code   string
		digits int32
		ok     bool
	}{
		{"USD", 2, true},
		{"EUR", 2, true},
		{"JPY", 0, true},
		{"XAF", 0, true},
		{"PYG", 0, true},
		{"BHD", 3, true},
		{"IQD", 3, true},
		{"CLF", 4, true},
		{"XAU", 0, false}, // gold: no minor unit in ISO 4217
		{"XXX", 0, false}, // "no currency"
		{"USDD", 0, false},
		{"usd", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		digits, ok := LookupMinorDigits(tt.code)
		if digits != tt.digits || ok != tt.ok {
			t.Errorf("LookupMinorDigits(%q) = %d, %v; want %d, %v", tt.code, digits, ok, tt.digits, tt.ok)
		}
	}
}

// MinorDigitsFor must agree with ISO 4217 for every active currency code.
func TestMinorDigitsForMatchesISO4217(t *testing.T) {
	for code, iso := range iso4217MinorDigits {
		if got := MinorDigitsFor(code); got != iso {
			t.Errorf("MinorDigitsFor(%q) = %d, ISO 4217 = %d", code, got, iso)
		}
	}
}

// The 16 currencies MinorDigitsFor reported as 2 digits before v1.2.0.
func TestMinorDigitsForCorrectedCurrencies(t *testing.T) {
	want := map[string]int32{
		"BIF": 0, "DJF": 0, "GNF": 0, "KMF": 0, "PYG": 0, "RWF": 0,
		"UGX": 0, "UYI": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
		"IQD": 3, "LYD": 3,
		"CLF": 4, "UYW": 4,
	}
	for code, digits := range want {
		if got := MinorDigitsFor(code); got != digits {
			t.Errorf("MinorDigitsFor(%q) = %d, want %d", code, got, digits)
		}
	}
}

// Codes that are not active ISO 4217 currencies with a minor unit keep the
// documented fallback of 2.
func TestMinorDigitsForFallback(t *testing.T) {
	for _, code := range []string{"USDD", "usd", "", "XAU", "XXX"} {
		if got := MinorDigitsFor(code); got != 2 {
			t.Errorf("MinorDigitsFor(%q) = %d, want fallback 2", code, got)
		}
	}
}

// NewMoney must round to the corrected ISO 4217 minor unit.
func TestNewMoneyUsesISO4217MinorUnit(t *testing.T) {
	tests := []struct{ amount, currency, want string }{
		{"1500.50", "XAF", "1500"}, // 0 digits, half-even: 1500.5 -> 1500
		{"1501.50", "XOF", "1502"},
		{"10.5", "IQD", "10.500"},    // 3 digits
		{"1.23456", "CLF", "1.2346"}, // 4 digits
	}
	for _, tt := range tests {
		m, err := ParseMoney(tt.amount, tt.currency, RoundHalfEven)
		if err != nil {
			t.Fatalf("ParseMoney(%q, %q): %v", tt.amount, tt.currency, err)
		}
		if m.Amount.String() != tt.want {
			t.Errorf("ParseMoney(%q, %q) = %s, want %s", tt.amount, tt.currency, m.Amount, tt.want)
		}
	}
}

func TestISO4217TableIsWellFormed(t *testing.T) {
	for code, digits := range iso4217MinorDigits {
		if len(code) != 3 {
			t.Errorf("code %q is not three letters", code)
		}
		for _, c := range code {
			if c < 'A' || c > 'Z' {
				t.Errorf("code %q is not upper-case ASCII", code)
				break
			}
		}
		if digits < 0 || digits > 4 {
			t.Errorf("%s: %d minor digits is outside ISO 4217's range", code, digits)
		}
	}
}
