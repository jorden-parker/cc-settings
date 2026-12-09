package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type listSearch struct {
	term   string
	typing bool
}

func (s *listSearch) active() bool {
	return s.typing || s.term != ""
}

func (s *listSearch) clear() {
	s.term, s.typing = "", false
}

func (s *listSearch) matches(texts ...string) bool {
	if s.term == "" {
		return true
	}
	return containsFold(s.term, texts...)
}

func (s *listSearch) typeKey(key tea.KeyPressMsg) (termChanged bool) {
	if key.String() == "backspace" {
		s.term = withoutLastRune(s.term)
		return true
	}
	if key.Text == "" {
		return false
	}
	s.term += key.Text
	return true
}

func (s *listSearch) line(resultCount int) string {
	cursor := ""
	if s.typing {
		cursor = "▏"
	}
	return styleAccent.Render("Search: "+s.term+cursor) + styleDim.Render("  "+countLabel(resultCount, "match", "matches"))
}

func containsFold(needle string, texts ...string) bool {
	lowered := strings.ToLower(needle)
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), lowered) {
			return true
		}
	}
	return false
}

func withoutLastRune(text string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	return string(runes[:len(runes)-1])
}

func countLabel(count int, singular, pluralForm string) string {
	if count == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(count) + " " + pluralForm
}

func visibleIndices(total int, search *listSearch, searchable func(index int) []string) []int {
	indices := make([]int, 0, total)
	for index := 0; index < total; index++ {
		if search.matches(searchable(index)...) {
			indices = append(indices, index)
		}
	}
	return indices
}

func indexOfRunes(haystack, needle []rune, from int) int {
	for start := max(0, from); start+len(needle) <= len(haystack); start++ {
		if string(haystack[start:start+len(needle)]) == string(needle) {
			return start
		}
	}
	return -1
}
