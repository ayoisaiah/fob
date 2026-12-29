package app

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// searchList holds the shared filter-input, cursor, and scroll state used by
// both the main TUI account list and the interactive import picker.
type searchList struct {
	query     textinput.Model
	cursor    int
	offset    int
	searching bool
}

func (s *searchList) resize(width, pad int) {
	s.query.SetWidth(max(1, width-pad))
	s.query.SetCursor(s.query.Position())
}

func (s *searchList) focusSearch() tea.Cmd {
	s.searching = true
	return s.query.Focus()
}

func (s *searchList) handleSearchEsc(onClear func()) {
	if s.query.Value() != "" {
		s.query.Reset()
		onClear()

		return
	}

	s.searching = false
	s.query.Blur()
}

func (s *searchList) updateQuery(msg tea.Msg, onChange func()) tea.Cmd {
	before := s.query.Value()

	var cmd tea.Cmd

	s.query, cmd = s.query.Update(msg)
	if s.query.Value() != before {
		onChange()
	}

	return cmd
}

func (s *searchList) step(total, delta int, selectable func(int) bool) {
	for i := s.cursor + delta; i >= 0 && i < total; i += delta {
		if selectable == nil || selectable(i) {
			s.cursor = i
			return
		}
	}
}

func (s *searchList) jump(total int, top bool, selectable func(int) bool) {
	start, delta := 0, 1
	if !top {
		start, delta = total-1, -1
	}

	for i := start; i >= 0 && i < total; i += delta {
		if selectable == nil || selectable(i) {
			s.cursor = i
			return
		}
	}
}
