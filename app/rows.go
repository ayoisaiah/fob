package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

type row struct {
	item           *vault.Item
	header         string
	issuerMatches  []int
	accountMatches []int
	showIssuer     bool
}

// Match offsets for StyleRunes are rune indices, even after a multibyte prefix.
func matchPositions(value, query string) []int {
	if query == "" {
		return nil
	}

	var positions []int

	offset := 0

	rest := strings.ToLower(value)
	for {
		before, after, found := strings.Cut(rest, query)
		if !found {
			return positions
		}

		offset += utf8.RuneCountInString(before)
		for range query {
			positions = append(positions, offset)
			offset++
		}

		rest = after
	}
}

func buildRows(accounts []vault.Item, query string, pinned map[string]bool) []row {
	query = strings.ToLower(query)

	var pins, others []row

	for i := range accounts {
		it := &accounts[i]

		r := row{
			item:           it,
			issuerMatches:  matchPositions(it.Issuer, query),
			accountMatches: matchPositions(it.Account, query),
		}
		if query != "" && len(r.issuerMatches)+len(r.accountMatches) == 0 {
			continue
		}

		if pinned[it.Label()] {
			pins = append(pins, r)
		} else {
			others = append(others, r)
		}
	}

	var rows []row

	addGroup := func(name string, group []row) {
		if len(group) == 0 {
			return
		}

		slices.SortFunc(group, func(a, b row) int {
			return cmp.Or(
				strings.Compare(strings.ToLower(a.item.Issuer), strings.ToLower(b.item.Issuer)),
				strings.Compare(strings.ToLower(a.item.Account), strings.ToLower(b.item.Account)),
				strings.Compare(a.item.Label(), b.item.Label()),
			)
		})

		if name != "" {
			rows = append(rows, row{header: fmt.Sprintf("%s %d", name, len(group))})
		}

		for i, r := range group {
			r.showIssuer = query != "" || i == 0 || group[i-1].item.Issuer != r.item.Issuer
			rows = append(rows, r)
		}
	}
	addGroup(localize.T("tui.group.pinned"), pins)

	if len(pins) > 0 && len(others) > 0 {
		rows = append(rows, row{}) // Non-selectable divider between groups.
	}

	name := ""
	if query != "" {
		name = localize.T("tui.group.matches")
	} else if len(pins) > 0 {
		name = localize.T("tui.group.all")
	}

	addGroup(name, others)

	return rows
}
