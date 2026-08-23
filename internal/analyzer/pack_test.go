package analyzer

import (
	"strings"
	"testing"
)

func TestEstimateTokensConservative(t *testing.T) {
	if EstimateTokens("") != 0 {
		t.Fatal()
	}
	// 100 runes → 50 tokens при runesPerToken=2
	s := strings.Repeat("я", 100)
	if got := EstimateTokens(s); got != 50 {
		t.Fatalf("got %d", got)
	}
}

func TestPackAllFitsOneDose(t *testing.T) {
	corpus := "Объект закупки: бумага\n\n### Документ: a.txt\n" + strings.Repeat("текст ", 100) +
		"\n### Документ: b.txt\n" + strings.Repeat("файл ", 80)
	doses := PackCorpusToDoses(corpus, PackPlan{
		SafeTokens: 31000,
		HardTokens: 32000,
		System:     "system prompt short",
		UserFocus:  "оцени закупку",
		Title:      "t",
		RegNumber:  "1",
		Law:        "44",
	})
	if len(doses) != 1 {
		t.Fatalf("want 1 dose, got %d", len(doses))
	}
	if doses[0].MoreComing {
		t.Fatal("single dose must not have more coming")
	}
	total := EstimateTokens("system prompt short") + EstimateTokens(buildDoseUser("t", "1", "44", doses[0], doses[0].Text, "оцени закупку"))
	if total > 32000 {
		t.Fatalf("exceeds hard: %d", total)
	}
}

func TestPackSplitsByFilesLikeExample(t *testing.T) {
	// Эмуляция примера: файлы ~13k/15k/11k/5k «токенов» оценки + system/user.
	// При runesPerToken=2 → N токенов ≈ 2N рун.
	mk := func(name string, tokens int) string {
		return "### Документ: " + name + "\n" + strings.Repeat("ж", tokens*runesPerToken)
	}
	corpus := "Карточка закупки meta\n\n" +
		mk("1.txt", 13000) + "\n" +
		mk("2.txt", 15000) + "\n" +
		mk("3.txt", 11000) + "\n" +
		mk("4.txt", 5000)

	sys := strings.Repeat("S", 500*runesPerToken)  // ~500 tok
	focus := strings.Repeat("U", 1000*runesPerToken) // ~1000 tok

	doses := PackCorpusToDoses(corpus, PackPlan{
		SafeTokens: 31000,
		HardTokens: 32000,
		System:     sys,
		UserFocus:  focus,
		Title:      "t",
		RegNumber:  "r",
		Law:        "44",
	})
	if len(doses) < 2 {
		t.Fatalf("expected split into >=2 doses, got %d", len(doses))
	}
	for _, d := range doses {
		user := buildDoseUser("t", "r", "44", d, d.Text, focus)
		total := EstimateTokens(sys) + EstimateTokens(user)
		if total > 32000 {
			t.Fatalf("dose %d/%d input tokens %d > 32000", d.Index, d.Total, total)
		}
		if total > 31000+200 { // небольшой допуск на оценку wrap
			// должно стремиться к safe; hard — абсолют
			t.Logf("dose %d tokens≈%d (safe=31000)", d.Index, total)
		}
	}
}

func TestPackNeverExceedsHard(t *testing.T) {
	// Один огромный файл — режется, каждый срез ≤ hard.
	corpus := "### Документ: big.txt\n" + strings.Repeat("я", 200000)
	doses := PackCorpusToDoses(corpus, PackPlan{
		SafeTokens: 31000,
		HardTokens: 32000,
		System:     "sys",
		UserFocus:  "focus",
	})
	if len(doses) < 2 {
		t.Fatalf("want multiple doses, got %d", len(doses))
	}
	for _, d := range doses {
		user := buildDoseUser("", "", "", d, d.Text, "focus")
		total := EstimateTokens("sys") + EstimateTokens(user)
		if total > 32000 {
			t.Fatalf("dose %d exceeds hard: %d", d.Index, total)
		}
	}
}

func TestSplitCorpusPartsMarkers(t *testing.T) {
	corpus := "Объект: X\nЗакон: 44\n\n### Документ: a.pdf\nAAA\n\n### Документ: b.pdf\nBBB"
	meta, docs := SplitCorpusParts(corpus)
	if !strings.Contains(meta.Text, "Объект: X") {
		t.Fatalf("meta=%q", meta.Text)
	}
	if len(docs) != 2 {
		t.Fatalf("docs=%d", len(docs))
	}
	if docs[0].Name != "a.pdf" || docs[1].Name != "b.pdf" {
		t.Fatalf("%q %q", docs[0].Name, docs[1].Name)
	}
}
