package app

import (
	"strings"
	"testing"
)

func TestValidPhone(t *testing.T) {
	for number, want := range map[string]bool{
		"+70003100001asd":    false,
		"+70003100001":       true,
		"+70009900002":       true,
		"+7 (999) 123-45-67": true,
		"8 999 123-45-67":    true,
		"123-45-67":          true,
		"+123456789012345":   true,
		"+1234567890123456":  false,
		"123-456":            false,
		"+7 (999 123-45-67":  false,
		"+7 999+123-45-67":   false,
		"":                   false,
	} {
		if got := validPhone(number); got != want {
			t.Errorf("validPhone(%q) = %t, want %t", number, got, want)
		}
	}
}

func TestValidEmail(t *testing.T) {
	for address, want := range map[string]bool{
		"shared.contact@fitness.test":             true,
		"client+tag@fitness.test":                 true,
		".client@fitness.test":                    false,
		"client.@fitness.test":                    false,
		"shared..contact@fitness.test":            false,
		strings.Repeat("a", 64) + "@fitness.test": true,
		strings.Repeat("a", 65) + "@fitness.test": false,
	} {
		if got := validEmail(address); got != want {
			t.Errorf("validEmail(%q) = %t, want %t", address, got, want)
		}
	}
}
