package ui

import "strconv"

func buttonClass(k ButtonKind) string {
	if k == "" {
		k = ButtonPrimary
	}
	return "ui-button ui-button--" + string(k)
}

func buttonType(t string) string {
	if t == "" {
		return "button"
	}
	return t
}

func fieldType(t string) string {
	if t == "" {
		return "text"
	}
	return t
}

func columnCount(cols []string) string {
	n := len(cols)
	if n < 1 {
		n = 1
	}
	return strconv.Itoa(n)
}
