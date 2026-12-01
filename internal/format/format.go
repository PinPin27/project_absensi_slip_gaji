package format

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Rupiah memformat decimal.Decimal ke format tampilan Indonesia: Rp 1.234.567,89
func Rupiah(d decimal.Decimal) string {
	str := d.StringFixed(2)
	isNegative := false
	if strings.HasPrefix(str, "-") {
		isNegative = true
		str = str[1:]
	}

	parts := strings.Split(str, ".")
	intPart := parts[0]
	decPart := "00"
	if len(parts) > 1 {
		decPart = parts[1]
	}

	var result []byte
	l := len(intPart)
	for i := 0; i < l; i++ {
		if i > 0 && (l-i)%3 == 0 {
			result = append(result, '.')
		}
		result = append(result, intPart[i])
	}

	formatted := "Rp " + string(result) + "," + decPart
	if isNegative {
		return "-" + formatted
	}
	return formatted
}

// RupiahAny menerima berbagai tipe dan memformat ke Rupiah
func RupiahAny(val any) string {
	if val == nil {
		return "Rp 0,00"
	}
	switch v := val.(type) {
	case decimal.Decimal:
		return Rupiah(v)
	case *decimal.Decimal:
		if v == nil {
			return "Rp 0,00"
		}
		return Rupiah(*v)
	case int:
		return Rupiah(decimal.NewFromInt(int64(v)))
	case int64:
		return Rupiah(decimal.NewFromInt(v))
	case float64:
		return Rupiah(decimal.NewFromFloat(v))
	case string:
		d, err := decimal.NewFromString(v)
		if err != nil {
			return v
		}
		return Rupiah(d)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// Tanggal memformat waktu ke format tanggal: YYYY-MM-DD
func Tanggal(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

// TanggalID memformat tanggal ke format lengkap bahasa Indonesia: 26 Okt 2026
func TanggalID(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	bulan := [...]string{
		"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
		"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
	}
	return fmt.Sprintf("%d %s %d", t.Day(), bulan[t.Month()-1], t.Year())
}

// DateTimeID memformat waktu lengkap: 26 Okt 2026, 07:15
func DateTimeID(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	bulan := [...]string{
		"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
		"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
	}
	return fmt.Sprintf("%d %s %d, %02d:%02d", t.Day(), bulan[t.Month()-1], t.Year(), t.Hour(), t.Minute())
}

// FormatJam memformat waktu jam: 07:00
func FormatJam(t *time.Time) string {
	if t == nil || t.IsZero() {
		return "-"
	}
	return t.Format("15:04")
}

// FormatDTLocal memformat waktu untuk atribut value input type="datetime-local": 2006-01-02T15:04
func FormatDTLocal(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02T15:04")
}
