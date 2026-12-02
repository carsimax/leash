package reviewtransaction

import (
	"strings"
)

func hash(char string) string {
	return "sha256:" + strings.Repeat(char, 64)
}

func tree(char string) string {
	return strings.Repeat(char, 40)
}
