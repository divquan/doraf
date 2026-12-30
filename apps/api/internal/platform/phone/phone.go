// Package phone reads Ghanaian phone numbers.
package phone

import (
	"regexp"
	"strings"
)

var (
	notDigits = regexp.MustCompile(`[^0-9]`)
	ghanaian  = regexp.MustCompile(`^233\d{9}$`)
)

// Digits drops everything else, such as spaces.
func Digits(value string) string { return notDigits.ReplaceAllString(value, "") }

// Parse returns a number in any common notation as 233XXXXXXXXX.
func Parse(value string) (number string, ok bool) {
	number = Digits(value)
	if local, isLocal := strings.CutPrefix(number, "0"); isLocal {
		number = "233" + local
	}
	return number, ghanaian.MatchString(number)
}

// Mask shows only the last four digits.
func Mask(number string) string {
	return "+233 •• ••• " + number[len(number)-4:]
}
