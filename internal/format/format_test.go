package format

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestRupiah(t *testing.T) {
	tests := []struct {
		name     string
		input    decimal.Decimal
		expected string
	}{
		{
			name:     "Nilai nol",
			input:    decimal.Zero,
			expected: "Rp 0,00",
		},
		{
			name:     "Nilai positif standar",
			input:    decimal.NewFromInt(100000),
			expected: "Rp 100.000,00",
		},
		{
			name:     "Nilai jutaan dengan desimal",
			input:    decimal.RequireFromString("1234567.89"),
			expected: "Rp 1.234.567,89",
		},
		{
			name:     "Nilai negatif",
			input:    decimal.RequireFromString("-12500"),
			expected: "-Rp 12.500,00",
		},
		{
			name:     "Nilai puluhan juta",
			input:    decimal.RequireFromString("34567890.50"),
			expected: "Rp 34.567.890,50",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Rupiah(tt.input)
			if got != tt.expected {
				t.Errorf("Rupiah(%v) = %v; ingin %v", tt.input, got, tt.expected)
			}
		})
	}
}

func TestTanggalID(t *testing.T) {
	tm := time.Date(2026, 10, 26, 7, 15, 0, 0, time.UTC)
	expected := "26 Okt 2026"
	got := TanggalID(tm)
	if got != expected {
		t.Errorf("TanggalID() = %v; ingin %v", got, expected)
	}
}

func TestDateTimeID(t *testing.T) {
	tm := time.Date(2026, 10, 26, 7, 15, 0, 0, time.UTC)
	expected := "26 Okt 2026, 07:15"
	got := DateTimeID(tm)
	if got != expected {
		t.Errorf("DateTimeID() = %v; ingin %v", got, expected)
	}
}
