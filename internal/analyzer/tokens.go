package analyzer

import (
	"unicode/utf8"
)

const (
	// DefaultTokenBudgetSafe — целевой потолок входного контекста (запас до hard).
	DefaultTokenBudgetSafe = 31000
	// DefaultTokenBudgetHard — абсолютный запрет: в LLM нельзя слать больше.
	DefaultTokenBudgetHard = 32000
	// runesPerToken — консервативная оценка для кириллицы/смешанного текста.
	// Меньше runes/token ⇒ завышаем число токенов ⇒ не превышаем hard-лимит.
	runesPerToken = 2
)

// EstimateTokens оценивает число токенов входного текста (завышает, чтобы не выйти за hard).
func EstimateTokens(s string) int {
	n := utf8.RuneCountInString(s)
	if n <= 0 {
		return 0
	}
	return (n + runesPerToken - 1) / runesPerToken
}

// clampTokenBudgets нормализует safe/hard и гарантирует safe < hard ≤ 32000.
func clampTokenBudgets(safe, hard int) (int, int) {
	if hard <= 0 || hard > DefaultTokenBudgetHard {
		hard = DefaultTokenBudgetHard
	}
	if safe <= 0 {
		safe = DefaultTokenBudgetSafe
	}
	if safe >= hard {
		safe = hard - 1000
	}
	if safe < 1000 {
		safe = hard / 2
		if safe < 1000 {
			safe = 1000
		}
	}
	return safe, hard
}
