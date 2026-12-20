package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ayoisaiah/fob/internal/account"

	"github.com/ayoisaiah/fob/internal/localize"
)

const (
	rankExactLabel = iota
	rankExactIssuer
	rankPrefix
	rankSubstring
	rankFuzzy
)

type row struct {
	item           *account.Entry
	header         string
	issuerKey      string
	accountKey     string
	issuerMatches  []int
	accountMatches []int
	rank           int
	pinIndex       int
	showIssuer     bool
}

func toLowerRunes(s string) []rune {
	runes := []rune(s)
	for i, r := range runes {
		runes[i] = unicode.ToLower(r)
	}

	return runes
}

// substringPositions returns every matching rune index for term inside value.
func substringPositions(value, term []rune) ([]int, bool) {
	if len(term) == 0 || len(term) > len(value) {
		return nil, false
	}

	var positions []int

	for i := 0; i <= len(value)-len(term); {
		if slices.Equal(value[i:i+len(term)], term) {
			for j := range len(term) {
				positions = append(positions, i+j)
			}

			i += len(term)

			continue
		}

		i++
	}

	return positions, len(positions) > 0
}

// fuzzyPositions returns ordered subsequence rune indices for term inside value.
func fuzzyPositions(value, term []rune) ([]int, bool) {
	if len(term) == 0 || len(term) > len(value) {
		return nil, false
	}

	positions := make([]int, 0, len(term))
	ti := 0

	for i, r := range value {
		if r == term[ti] {
			positions = append(positions, i)

			ti++
			if ti == len(term) {
				return positions, true
			}
		}
	}

	return nil, false
}

func splitLabelMatches(positions []int, issuerLen int) (issuerMatches, accountMatches []int) {
	if len(positions) == 0 {
		return nil, nil
	}

	slices.Sort(positions)
	positions = slices.Compact(positions)

	for _, idx := range positions {
		if idx < issuerLen {
			issuerMatches = append(issuerMatches, idx)
		} else if idx > issuerLen {
			// Skip the ':' separator between issuer and account.
			accountMatches = append(accountMatches, idx-issuerLen-1)
		}
	}

	return issuerMatches, accountMatches
}

func matchItem(it *account.Entry, fullQuery []rune, terms [][]rune) (row, bool) {
	if len(terms) == 0 {
		return row{item: it}, true
	}

	labelRunes := toLowerRunes(it.Label())
	issuerLen := utf8.RuneCountInString(it.Issuer)

	var positions []int

	allSubstring := true

	for _, term := range terms {
		pos, ok := substringPositions(labelRunes, term)
		if !ok {
			allSubstring = false
			pos, ok = fuzzyPositions(labelRunes, term)

			if !ok {
				return row{}, false
			}
		}

		positions = append(positions, pos...)
	}

	rank := rankFuzzy

	switch {
	case slices.Equal(labelRunes, fullQuery):
		rank = rankExactLabel
	case slices.Equal(toLowerRunes(it.Issuer), fullQuery):
		rank = rankExactIssuer
	case len(fullQuery) <= len(labelRunes) && slices.Equal(labelRunes[:len(fullQuery)], fullQuery):
		rank = rankPrefix
	case allSubstring:
		rank = rankSubstring
	}

	issuerMatches, accountMatches := splitLabelMatches(positions, issuerLen)

	return row{
		item:           it,
		issuerMatches:  issuerMatches,
		accountMatches: accountMatches,
		rank:           rank,
	}, true
}

func prepareQuery(query string) (fullQuery []rune, terms [][]rune) {
	trimmed := strings.TrimSpace(query)
	fullQuery = toLowerRunes(trimmed)
	rawTerms := strings.Fields(trimmed)

	terms = make([][]rune, len(rawTerms))
	for i, term := range rawTerms {
		terms[i] = toLowerRunes(term)
	}

	return fullQuery, terms
}

func buildRows(accounts []account.Entry, query string) []row {
	fullQuery, terms := prepareQuery(query)
	hasQuery := len(terms) > 0

	var pins, others []row

	for i := range accounts {
		it := &accounts[i]

		r, ok := matchItem(it, fullQuery, terms)
		if !ok {
			continue
		}

		if it.IsPinned() {
			pins = append(pins, r)
		} else {
			others = append(others, r)
		}
	}

	var rows []row

	addGroup := func(name string, group []row, isPinned bool) {
		if len(group) == 0 {
			return
		}

		for i := range group {
			group[i].issuerKey = strings.ToLower(group[i].item.Issuer)
			group[i].accountKey = strings.ToLower(group[i].item.Account)
		}

		slices.SortFunc(group, func(a, b row) int {
			pinOrder := 0

			if isPinned {
				aOrdered, bOrdered := a.item.PinOrder > 0, b.item.PinOrder > 0
				switch {
				case aOrdered && !bOrdered:
					pinOrder = -1
				case !aOrdered && bOrdered:
					pinOrder = 1
				case aOrdered && bOrdered:
					pinOrder = cmp.Compare(a.item.PinOrder, b.item.PinOrder)
				}
			}

			return cmp.Or(
				cmp.Compare(a.rank, b.rank),
				pinOrder,
				strings.Compare(a.issuerKey, b.issuerKey),
				strings.Compare(a.accountKey, b.accountKey),
				strings.Compare(a.item.Label(), b.item.Label()),
			)
		})

		if name != "" {
			rows = append(rows, row{header: fmt.Sprintf("%s %d", name, len(group))})
		}

		for i := range group {
			if isPinned {
				group[i].pinIndex = i + 1
			}

			group[i].showIssuer = hasQuery || i == 0 ||
				group[i-1].item.Issuer != group[i].item.Issuer
			rows = append(rows, group[i])
		}
	}
	addGroup(localize.T("tui.group.pinned"), pins, true)

	if len(pins) > 0 && len(others) > 0 {
		rows = append(rows, row{}) // Non-selectable divider between groups.
	}

	name := ""
	if hasQuery {
		name = localize.T("tui.group.matches")
	} else if len(pins) > 0 {
		name = localize.T("tui.group.all")
	}

	addGroup(name, others, false)

	return rows
}
