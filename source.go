package estilo

import (
	"strings"
	"unicode/utf8"
)

const (
	asciiCaseBit   = 0x20
	hexLetterValue = 10
)

func codePointAt(text string, index int) (rune, int) {
	character := text[index]
	if character >= utf8.RuneSelf {
		return utf8.DecodeRuneInString(text[index:])
	}

	switch character {
	case 0:
		return utf8.RuneError, 1
	case '\r', '\f':
		return '\n', whitespaceLength(text, index)
	default:
		return rune(character), 1
	}
}

func whitespaceLength(text string, index int) int {
	if index >= len(text) || !isWhitespaceByte(text[index]) {
		return 0
	}

	if strings.HasPrefix(text[index:], "\r\n") {
		return len("\r\n")
	}

	return 1
}

func isWhitespaceByte(character byte) bool {
	return character == ' ' || character == '\t' || isNewlineByte(character)
}

func isNewlineByte(character byte) bool {
	return character == '\n' || character == '\r' || character == '\f'
}

func isDigit[Character byte | rune](character Character) bool {
	return '0' <= character && character <= '9'
}

func isHexDigit(character byte) bool {
	return isDigit(character) || 'a' <= character && character <= 'f' ||
		'A' <= character && character <= 'F'
}

func hexDigitValue(character byte) byte {
	if isDigit(character) {
		return character - '0'
	}

	return character | asciiCaseBit - 'a' + hexLetterValue
}

func numberEnd(text string, index int) int {
	if text[index] == '+' || text[index] == '-' {
		index++
	}

	index = digitsEnd(text, index)

	if index+1 < len(text) && text[index] == '.' && isDigit(text[index+1]) {
		index = digitsEnd(text, index+1)
	}

	return exponentEnd(text, index)
}

func exponentEnd(text string, index int) int {
	if index+1 >= len(text) || text[index]|asciiCaseBit != 'e' {
		return index
	}

	exponent := index + 1
	if text[exponent] == '+' || text[exponent] == '-' {
		exponent++
	}

	if exponent >= len(text) || !isDigit(text[exponent]) {
		return index
	}

	return digitsEnd(text, exponent)
}

func digitsEnd(text string, index int) int {
	for index < len(text) && isDigit(text[index]) {
		index++
	}

	return index
}

func isLetter(character byte) bool {
	return 'a' <= character && character <= 'z' || 'A' <= character && character <= 'Z'
}

func asciiLower(name string) string {
	for index := range len(name) {
		if 'A' <= name[index] && name[index] <= 'Z' {
			lower := []byte(name)
			for rest := index; rest < len(lower); rest++ {
				lower[rest] = lowerByte(lower[rest])
			}

			return string(lower)
		}
	}

	return name
}

func asciiEqualFold(left, right string) bool {
	if len(left) != len(right) {
		return false
	}

	for index := range len(left) {
		if lowerByte(left[index]) != lowerByte(right[index]) {
			return false
		}
	}

	return true
}

func lowerByte(character byte) byte {
	if 'A' <= character && character <= 'Z' {
		return character + 'a' - 'A'
	}

	return character
}
