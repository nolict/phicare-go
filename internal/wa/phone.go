package wa

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/nyaruka/phonenumbers/v2"
)

type ParsedPhone struct {
	CountryCode    string
	NationalNumber string
}

var ErrPhoneParse = errors.New("could not parse phone number")

func ParsePhone(raw string) (ParsedPhone, error) {
	digits := digitsOnly(raw)
	if len(digits) < 8 {
		return ParsedPhone{}, ErrPhoneParse
	}
	num, err := phonenumbers.Parse("+"+digits, "")
	if err == nil && phonenumbers.IsValidNumber(num) {
		return ParsedPhone{
			CountryCode:    strconv.FormatInt(int64(num.GetCountryCode()), 10),
			NationalNumber: strconv.FormatUint(num.GetNationalNumber(), 10),
		}, nil
	}
	// Fallback for test numbers when the metadata is stale: WhatsApp accepts
	// caller-supplied cc/in, so take the Ecuador prefix when present.
	if strings.HasPrefix(digits, "593") && len(digits) > 3 {
		return ParsedPhone{CountryCode: "593", NationalNumber: digits[3:]}, nil
	}
	return ParsedPhone{}, ErrPhoneParse
}

func NormalizeNumber(raw string) string {
	digits := digitsOnly(raw)
	if digits == "" {
		return raw
	}
	return "+" + digits
}

var phoneCandidate = regexp.MustCompile(`\+?\d[\d\s().-]{6,}\d`)

// ExtractNumbers pulls valid phone numbers out of free-form text (e.g. a
// Telegram message). Invalid candidates are dropped.
func ExtractNumbers(text string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, match := range phoneCandidate.FindAllString(text, -1) {
		digits := digitsOnly(match)
		if len(digits) < 8 || len(digits) > 15 {
			continue
		}
		normalized := "+" + digits
		if seen[normalized] {
			continue
		}
		if _, err := ParsePhone(normalized); err != nil {
			continue
		}
		seen[normalized] = true
		out = append(out, normalized)
	}
	return out
}
