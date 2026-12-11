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
		{"XAF", 0, true}, // MinorDigitsFor returns 2 here
		{"PYG", 0, true},
		{"BHD", 3, true},
		{"IQD", 3, true}, // MinorDigitsFor returns 2 here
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

// The legacy exception table behind MinorDigitsFor must never contradict
// ISO 4217: every code it lists must be in the ISO table with the same value.
func TestMinorDigitsTableAgreesWithISO4217(t *testing.T) {
	for code, legacy := range minorDigits {
		iso, ok := iso4217MinorDigits[code]
		if !ok {
			t.Errorf("%s is in minorDigits but not in iso4217MinorDigits", code)
			continue
		}
		if iso != legacy {
			t.Errorf("%s: minorDigits = %d, ISO 4217 = %d", code, legacy, iso)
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
