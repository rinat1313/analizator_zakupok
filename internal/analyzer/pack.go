package analyzer

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// DocPart — один файл/секция корпуса (или преамбула карточки закупки).
type DocPart struct {
	Name string
	Text string
}

// PackPlan — бюджет упаковки срезов под LLM.
type PackPlan struct {
	SafeTokens int // целевой потолок (обычно 31000)
	HardTokens int // абсолютный потолок (обычно 32000)
	System     string
	UserFocus  string // пользовательский промпт / целевой вопрос
	Title      string
	RegNumber  string
	Law        string
}

// SplitCorpusParts выделяет преамбулу (карточка) и документы по маркерам core/файлов.
func SplitCorpusParts(corpus string) (meta DocPart, docs []DocPart) {
	corpus = strings.TrimSpace(corpus)
	if corpus == "" {
		return DocPart{}, nil
	}

	// Маркеры, которыми core/файлы помечают документы.
	type cut struct {
		idx  int
		name string
		body int // start of body after header line
	}
	var cuts []cut
	lines := strings.Split(corpus, "\n")
	offset := 0
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		name := ""
		switch {
		case strings.HasPrefix(trim, "### Документ:"):
			name = strings.TrimSpace(strings.TrimPrefix(trim, "### Документ:"))
		case strings.HasPrefix(trim, "--- документ"):
			name = strings.TrimSpace(strings.Trim(trim, "- "))
		case strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") && len(trim) > 2:
			name = strings.TrimSpace(trim[1 : len(trim)-1])
		}
		if name != "" {
			body := offset + len(line) + 1
			if i == len(lines)-1 {
				body = offset + len(line)
			}
			cuts = append(cuts, cut{idx: offset, name: name, body: body})
		}
		offset += len(line) + 1
	}

	if len(cuts) == 0 {
		return DocPart{Name: "corpus", Text: corpus}, nil
	}

	if cuts[0].idx > 0 {
		pre := strings.TrimSpace(corpus[:cuts[0].idx])
		if pre != "" {
			meta = DocPart{Name: "meta", Text: pre}
		}
	}
	for i, c := range cuts {
		end := len(corpus)
		if i+1 < len(cuts) {
			end = cuts[i+1].idx
		}
		start := c.body
		if start > end {
			start = c.idx
		}
		text := strings.TrimSpace(corpus[start:end])
		if text == "" {
			continue
		}
		docs = append(docs, DocPart{Name: c.name, Text: text})
	}
	if len(docs) == 0 && meta.Text == "" {
		return DocPart{Name: "corpus", Text: corpus}, nil
	}
	return meta, docs
}

// PackCorpusToDoses собирает срезы: либо всё сразу, либо пачки целых файлов
// под safe-бюджет (system + user + meta + docs). Никогда не планирует > hard.
func PackCorpusToDoses(corpus string, plan PackPlan) []Dose {
	plan.SafeTokens, plan.HardTokens = clampTokenBudgets(plan.SafeTokens, plan.HardTokens)
	meta, docs := SplitCorpusParts(corpus)
	if meta.Text == "" && len(docs) == 0 {
		return nil
	}
	if len(docs) == 0 {
		docs = []DocPart{{Name: meta.Name, Text: meta.Text}}
		meta = DocPart{}
	}

	overhead := packOverheadTokens(plan)
	metaTok := EstimateTokens(meta.Text)
	docBudget := plan.SafeTokens - overhead - metaTok
	if docBudget < 500 {
		docBudget = 500
	}
	// Жёстко: overhead + meta + docBudget не должен превышать hard.
	if overhead+metaTok+docBudget > plan.HardTokens {
		docBudget = plan.HardTokens - overhead - metaTok
		if docBudget < 200 {
			docBudget = 200
		}
	}

	totalDocs := 0
	for _, d := range docs {
		totalDocs += EstimateTokens(d.Text)
	}

	// Всё влезает — один срез.
	if overhead+metaTok+totalDocs <= plan.SafeTokens {
		text := joinPackText(meta, docs)
		return finalizeDoses([]Dose{{
			Text:      text,
			RuneCount: utf8.RuneCountInString(text),
			PageFrom:  1,
			PageTo:    1,
		}})
	}

	var packs [][]DocPart
	var cur []DocPart
	curTok := 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		packs = append(packs, cur)
		cur = nil
		curTok = 0
	}

	for _, d := range docs {
		dt := EstimateTokens(d.Text)
		if dt > docBudget {
			flush()
			// Один файл больше бюджета — режем по рунам (иначе нельзя уложиться в hard).
			for _, piece := range splitOversizedDoc(d, docBudget) {
				packs = append(packs, []DocPart{piece})
			}
			continue
		}
		if len(cur) > 0 && curTok+dt > docBudget {
			flush()
		}
		cur = append(cur, d)
		curTok += dt
	}
	flush()

	out := make([]Dose, 0, len(packs))
	for _, p := range packs {
		text := joinPackText(meta, p)
		// Финальный предохранитель: ужать, если оценка всё же > hard.
		text = enforceHardTokenLimit(text, plan)
		out = append(out, Dose{
			Text:      text,
			RuneCount: utf8.RuneCountInString(text),
			PageFrom:  1,
			PageTo:    max(1, len(p)),
		})
	}
	return finalizeDoses(out)
}

func packOverheadTokens(plan PackPlan) int {
	// Оценка «каркаса» user/system без текста порции и без meta/docs.
	var wrap strings.Builder
	fmt.Fprintf(&wrap, "Целевой вопрос анализа: %s\n", plan.UserFocus)
	fmt.Fprintf(&wrap, "Тендер: %s\nРегномер: %s\nЗакон: %s\n", plan.Title, plan.RegNumber, plan.Law)
	wrap.WriteString("Порция: 1 из 1\nСтраницы текста (примерно): 1–1\n")
	wrap.WriteString("ДОКУМЕНТЫ ЗАКОНЧИЛИСЬ: …\n\n--- ТЕКСТ ПОРЦИИ ---\n")
	return EstimateTokens(plan.System) + EstimateTokens(wrap.String()) + 64
}

func joinPackText(meta DocPart, docs []DocPart) string {
	var b strings.Builder
	if strings.TrimSpace(meta.Text) != "" {
		b.WriteString(strings.TrimSpace(meta.Text))
		b.WriteString("\n\n")
	}
	for i, d := range docs {
		if i > 0 {
			b.WriteString("\n\n")
		}
		name := d.Name
		if name == "" {
			name = fmt.Sprintf("документ %d", i+1)
		}
		fmt.Fprintf(&b, "### Документ: %s\n%s", name, strings.TrimSpace(d.Text))
	}
	return strings.TrimSpace(b.String())
}

func splitOversizedDoc(d DocPart, budgetTokens int) []DocPart {
	if budgetTokens < 200 {
		budgetTokens = 200
	}
	maxRunes := budgetTokens * runesPerToken
	runes := []rune(strings.TrimSpace(d.Text))
	if len(runes) == 0 {
		return nil
	}
	var out []DocPart
	part := 1
	for start := 0; start < len(runes); {
		end := start + maxRunes
		if end > len(runes) {
			end = len(runes)
		} else {
			end = preferRuneBreak(runes, start, end)
		}
		piece := strings.TrimSpace(string(runes[start:end]))
		if piece == "" {
			if end <= start {
				end = start + 1
			}
			start = end
			continue
		}
		name := d.Name
		if name == "" {
			name = "document"
		}
		out = append(out, DocPart{
			Name: fmt.Sprintf("%s (часть %d)", name, part),
			Text: piece,
		})
		part++
		start = end
	}
	return out
}

func enforceHardTokenLimit(text string, plan PackPlan) string {
	overhead := packOverheadTokens(plan)
	for i := 0; i < 8; i++ {
		total := overhead + EstimateTokens(text)
		if total <= plan.SafeTokens {
			return text
		}
		limit := plan.SafeTokens
		if total > plan.HardTokens {
			limit = plan.HardTokens
		}
		need := limit - overhead
		if need < 200 {
			need = 200
		}
		cur := EstimateTokens(text)
		factor := 0.7
		if cur > 0 {
			factor = float64(need) / float64(cur)
		}
		if factor > 0.9 {
			factor = 0.9
		}
		if factor < 0.3 {
			factor = 0.3
		}
		text = ShrinkDose(text, factor)
	}
	maxRunes := (plan.HardTokens - overhead) * runesPerToken
	if maxRunes < 200 {
		maxRunes = 200
	}
	r := []rune(text)
	if len(r) > maxRunes {
		text = strings.TrimSpace(string(r[:preferRuneBreak(r, 0, maxRunes)]))
	}
	return text
}

func finalizeDoses(doses []Dose) []Dose {
	total := len(doses)
	for i := range doses {
		doses[i].Index = i + 1
		doses[i].Total = total
		doses[i].MoreComing = i+1 < total
		if doses[i].PageFrom <= 0 {
			doses[i].PageFrom = 1
		}
		if doses[i].PageTo < doses[i].PageFrom {
			doses[i].PageTo = doses[i].PageFrom
		}
	}
	return doses
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
