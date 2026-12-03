package reel

import (
	"strconv"
	"strings"
	"unicode"
)

// Numbers are compared as digits: Whisper writes the same number as «10», «десять» or «10-й» from one take to the
// next, and that is not a difference of the reel. Simple cardinals 0–100 (with the forms of the genitive), compounds
// of tens and units («двадцать пять»), ordinals 1–10 in any form and the endings written after digits («2-й», «5-ти»)
// become the digits.
var cardinals = map[string]int{
	"ноль": 0, "нуль": 0, "один": 1, "одна": 1, "одно": 1,
	"два": 2, "две": 2, "двух": 2, "три": 3, "трех": 3, "четыре": 4, "четырех": 4,
	"пять": 5, "шесть": 6, "семь": 7, "восемь": 8, "девять": 9, "десять": 10,
	"одиннадцать": 11, "двенадцать": 12, "тринадцать": 13, "четырнадцать": 14, "пятнадцать": 15,
	"шестнадцать": 16, "семнадцать": 17, "восемнадцать": 18, "девятнадцать": 19,
	"двадцать": 20, "тридцать": 30, "сорок": 40, "сорока": 40, "пятьдесят": 50, "пятидесяти": 50,
	"шестьдесят": 60, "шестидесяти": 60, "семьдесят": 70, "семидесяти": 70, "восемьдесят": 80, "восьмидесяти": 80,
	"девяносто": 90, "девяноста": 90, "сто": 100, "ста": 100,
}

// ordinalStems are the stems of the ordinals 1–10, ordinalEndings the endings of their forms.
var (
	ordinalStems = []string{"перв", "втор", "трет", "четверт", "пят", "шест", "седьм", "восьм", "девят", "десят"}

	ordinalEndings = map[string]bool{
		"ый": true, "ой": true, "ий": true, "ая": true, "ое": true, "ые": true, "ого": true, "ому": true, "ым": true,
		"ом": true, "ую": true, "ых": true, "ыми": true, "ья": true, "ье": true, "ьи": true, "ьего": true, "ьему": true,
		"ьим": true, "ьем": true, "ью": true, "ьей": true, "ьих": true, "ей": true,
	}

	// digitEndings are written after digits: «2-й», «5-ти», «10-го».
	digitEndings = map[string]bool{
		"й": true, "я": true, "е": true, "го": true, "му": true, "ой": true, "ая": true, "ое": true, "ый": true,
		"ий": true, "х": true, "м": true, "ти": true, "ми": true, "ю": true, "ых": true, "ом": true,
	}
)

const (
	tensBase = 10
	maxTens  = 90
	minTens  = 20
)

// numberOf is the number a word names, if it is a cardinal (with the genitive in «и»: «пяти», «двадцати») or an
// ordinal 1–10.
func numberOf(word string) (int, bool) {
	if n, ok := cardinals[word]; ok {
		return n, true
	}

	if base, found := strings.CutSuffix(word, "и"); found {
		// the genitive of the cardinals ending in «ь»: пяти, десяти, двадцати
		if n, ok := cardinals[base+"ь"]; ok {
			return n, true
		}
	}

	for i, stem := range ordinalStems {
		if ending, found := strings.CutPrefix(word, stem); found && ordinalEndings[ending] {
			return i + 1, true
		}
	}

	return 0, false
}

// isDigits: the token is a number written in digits.
func isDigits(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}

	return true
}

// foldNumbers turns the numbers named by words into digits, joins a compound («двадцать пять» → 25) and drops the
// ending written after digits («2 й» → 2). The time of a joined token is of its first part.
func foldNumbers(tokens []Token) []Token {
	out := make([]Token, 0, len(tokens))

	for i := 0; i < len(tokens); i++ {
		t := tokens[i]

		if isDigits(t.Text) {
			out = append(out, t)

			if i+1 < len(tokens) && digitEndings[tokens[i+1].Text] {
				i++
			}

			continue
		}

		n, ok := numberOf(t.Text)
		if !ok {
			out = append(out, t)

			continue
		}

		if n >= minTens && n <= maxTens && n%tensBase == 0 && i+1 < len(tokens) {
			if unit, ok := numberOf(tokens[i+1].Text); ok && unit > 0 && unit < tensBase && isCardinal(tokens[i+1].Text) {
				n += unit
				i++
			}
		}

		out = append(out, Token{Text: strconv.Itoa(n), Time: t.Time})
	}

	return out
}

// isCardinal: the word is a cardinal (an ordinal after the tens is not a part of a compound: «двадцать первый» stays
// 20 and 1, as it is rare and ambiguous).
func isCardinal(word string) bool {
	_, ok := cardinals[word]

	return ok
}
