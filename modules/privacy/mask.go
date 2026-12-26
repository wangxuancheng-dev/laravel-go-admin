package privacy

import (
	"regexp"
	"strings"
)

// hidden stands in for what a mask leaves out; sensitive-value.tsx looks for it.
const hidden = "****"

// Phone keeps a number's last four digits, and what comes before the four
// ahead of those: 13812345678 is 138****5678.
func Phone(phone string) string {
	switch n := len(phone); {
	case n == 0:
		return ""
	case n < 8:
		return hidden
	default:
		return phone[:min(n-8, 6)] + hidden + phone[n-4:]
	}
}

// Email keeps the first letter and the domain: jane@example.com is j****@example.com.
func Email(email string) string {
	if email == "" {
		return ""
	}
	name, domain, ok := strings.Cut(email, "@")
	if !ok {
		return hidden
	}
	if runes := []rune(name); len(runes) > 1 {
		return string(runes[0]) + hidden + "@" + domain
	}
	return hidden + "@" + domain
}

// Account keeps the last four characters of a bank account number.
func Account(number string) string {
	switch n := len(number); {
	case n == 0:
		return ""
	case n < 8:
		return hidden
	default:
		return hidden + number[n-4:]
	}
}

var longNumber = regexp.MustCompile(`\d(?:[ -]?\d){7,}`)

// Text masks the account numbers in words a person wrote.
func Text(text string) string {
	return longNumber.ReplaceAllStringFunc(text, Account)
}

// Keep is what a form that was filled with current's mask means by sent:
// left as it was, the mask stands for current.
func Keep(sent, current string, mask func(string) string) string {
	if current != "" && sent == mask(current) {
		return current
	}
	return sent
}
