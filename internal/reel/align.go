package reel

import (
	"math"
	"strings"
	"unicode"
)

// The comparison of the heard text of a reel with the intended one (reel retranscribe, W1.3): both are normalized
// into tokens and aligned by a weighted Levenshtein distance over the tokens, where replacing a token costs by how
// unlike its characters are.
const (
	// NearJointReach (s): a difference this close to a joint names it (near_joint).
	NearJointReach = 0.5
	// substituteWeight: replacing a token costs substituteWeight × (1 − similarity), so a replaced word is cheaper
	// than a missing plus an extra one unless the two have nothing in common.
	substituteWeight = 2.0
	gapCost          = 1.0
	matchPrecision   = 1000
)

// Token is a normalized word with its time in the reel, seconds.
type Token struct {
	Text string
	Time float64
}

// Normalize brings a text to the words compared: lower case, ё → е, hyphens and dashes as spaces, no punctuation.
func Normalize(text string) []string {
	var b strings.Builder

	for _, r := range strings.ToLower(text) {
		switch {
		case r == 'ё':
			b.WriteRune('е')
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '\'' || r == '’' || unicode.Is(unicode.Mn, r):
			// an apostrophe or a combining mark stays inside the word
		default:
			b.WriteRune(' ')
		}
	}

	return strings.Fields(b.String())
}

// Tokens are the normalized tokens of a word, each at the time of the word.
func Tokens(word string, at float64) []Token {
	parts := Normalize(word)
	out := make([]Token, 0, len(parts))

	for _, p := range parts {
		out = append(out, Token{Text: p, Time: at})
	}

	return out
}

// Similarity of two tokens by their characters: 1 − Levenshtein distance / the longer length (1 — the same).
func Similarity(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)

	longer := max(len(ra), len(rb))
	if longer == 0 {
		return 1
	}

	return 1 - float64(levenshtein(ra, rb))/float64(longer)
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)

	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		cur[0] = i

		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}

			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}

		prev, cur = cur, prev
	}

	return prev[len(b)]
}

// alignOp is a step of the alignment: intended token I and heard token H (−1 — none).
type alignOp struct {
	i, h int
}

// align aligns the intended tokens with the heard ones: the steps in order, each pairing an intended token with a
// heard one (equal or replaced), or one of them with none (missing, extra).
func align(intended, heard []Token) []alignOp {
	n, m := len(intended), len(heard)

	cost := make([][]float64, n+1)
	for i := range cost {
		cost[i] = make([]float64, m+1)
		cost[i][0] = float64(i) * gapCost
	}

	for j := 1; j <= m; j++ {
		cost[0][j] = float64(j) * gapCost
	}

	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			sub := cost[i-1][j-1] + substituteWeight*(1-Similarity(intended[i-1].Text, heard[j-1].Text))
			cost[i][j] = min(sub, cost[i-1][j]+gapCost, cost[i][j-1]+gapCost)
		}
	}

	return backtrack(cost, intended, heard)
}

// backtrack walks the cost table back from the end; on ties a pair goes first, then a missing token.
func backtrack(cost [][]float64, intended, heard []Token) []alignOp {
	const tolerance = 1e-9

	i, j := len(intended), len(heard)
	ops := make([]alignOp, 0, max(i, j))

	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && math.Abs(cost[i][j]-cost[i-1][j-1]-
			substituteWeight*(1-Similarity(intended[i-1].Text, heard[j-1].Text))) < tolerance:
			i, j = i-1, j-1
			ops = append(ops, alignOp{i: i, h: j})
		case i > 0 && math.Abs(cost[i][j]-cost[i-1][j]-gapCost) < tolerance:
			i--
			ops = append(ops, alignOp{i: i, h: -1})
		default:
			j--
			ops = append(ops, alignOp{i: -1, h: j})
		}
	}

	for l, r := 0, len(ops)-1; l < r; l, r = l+1, r-1 {
		ops[l], ops[r] = ops[r], ops[l]
	}

	return ops
}

// Compare is retranscribe.json of the intended and heard tokens of a reel with its joints (reel times). Numbers are
// compared as digits (foldNumbers): «10» and «десять» are the same word.
func Compare(intended, heard []Token, joints []float64) *Retranscribe {
	intended, heard = foldNumbers(intended), foldNumbers(heard)
	out := &Retranscribe{Intended: joinTokens(intended), Heard: joinTokens(heard), Diffs: []RetranscribeDiff{}}

	matched := 0

	for _, op := range align(intended, heard) {
		var d RetranscribeDiff

		switch {
		case op.i >= 0 && op.h >= 0 && intended[op.i].Text == heard[op.h].Text:
			matched++

			continue
		case op.i >= 0 && op.h >= 0:
			d = RetranscribeDiff{
				Kind: ChangedDiffKind, ReelTime: intended[op.i].Time, Intended: intended[op.i].Text, Heard: heard[op.h].Text,
			}
		case op.i >= 0:
			d = RetranscribeDiff{Kind: MissingDiffKind, ReelTime: intended[op.i].Time, Intended: intended[op.i].Text}
		default:
			d = RetranscribeDiff{Kind: ExtraDiffKind, ReelTime: heard[op.h].Time, Heard: heard[op.h].Text}
		}

		d.ReelTime = roundTo(d.ReelTime, measurePrecision)
		d.Number = isDigits(d.Intended) || isDigits(d.Heard)
		d.NearJoint = NearJoint(joints, d.ReelTime, NearJointReach)
		out.Diffs = append(out.Diffs, d)
	}

	switch {
	case len(intended) > 0:
		out.Match = roundTo(float64(matched)/float64(len(intended)), matchPrecision)
	case len(heard) == 0:
		out.Match = 1
	}

	return out
}

// NearJoint is the joint nearest to the moment if it is within reach; nil if none is.
func NearJoint(joints []float64, at, reach float64) *float64 {
	var (
		nearest float64
		found   bool
	)

	for _, j := range joints {
		if math.Abs(j-at) <= reach+epsilon && (!found || math.Abs(j-at) < math.Abs(nearest-at)) {
			nearest, found = j, true
		}
	}

	if !found {
		return nil
	}

	return new(nearest)
}

func joinTokens(tokens []Token) string {
	texts := make([]string, 0, len(tokens))
	for _, t := range tokens {
		texts = append(texts, t.Text)
	}

	return strings.Join(texts, " ")
}
