package httpserver

import (
	"fmt"
	"sort"
	"testing"

	rankdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/domain"
)

// Таблица ключей по тирам даёт ровно тот порядок, которым раньше
// сортировал ?sort=level: доступные вперёд, внутри — по дистанции.
func TestTierRanksMatchLevelOrder(t *testing.T) {
	dan := 2
	for _, lvl := range []viewerLevel{{Kyu: 5}, {Kyu: 10}, {Kyu: 1}, {Kyu: 1, Dan: &dan}} {
		ranks := tierRanks(lvl)
		if len(ranks) != 18 {
			t.Fatalf("тиров 10 кю + 7 дан + «без тира», получили %d", len(ranks))
		}
		sort.SliceStable(ranks, func(i, j int) bool { return ranks[i].Key < ranks[j].Key })
		prevAvail, prevDist := true, -1
		for _, r := range ranks {
			var kyu, dn *int
			if r.Kyu != 0 {
				k := r.Kyu
				kyu = &k
			}
			if r.Dan != 0 {
				d := r.Dan
				dn = &d
			}
			avail := rankdomain.Available(lvl.Kyu, lvl.Dan, kyu, dn)
			dist := rankdomain.LevelDistance(lvl.Kyu, lvl.Dan, kyu, dn)
			if avail && !prevAvail {
				t.Errorf("уровень %+v: доступный тир %+v после недоступного", lvl, r)
			}
			if avail == prevAvail && dist < prevDist {
				t.Errorf("уровень %+v: дистанция убывает на %+v", lvl, r)
			}
			if avail != prevAvail {
				prevDist = -1
			}
			prevAvail = avail
			if dist > prevDist {
				prevDist = dist
			}
		}
	}
}

func TestNextTier(t *testing.T) {
	if k, d, ok := nextTier(viewerLevel{Kyu: 6}); !ok || d != nil || *k != 5 {
		t.Errorf("6 кю → 5 кю")
	}
	if k, d, ok := nextTier(viewerLevel{Kyu: 1}); !ok || k != nil || *d != 1 {
		t.Errorf("1 кю без дана → 1 дан")
	}
	three := 3
	if _, d, ok := nextTier(viewerLevel{Kyu: 1, Dan: &three}); !ok || *d != 4 {
		t.Errorf("3 дан → 4 дан")
	}
	seven := 7
	if _, _, ok := nextTier(viewerLevel{Kyu: 1, Dan: &seven}); ok {
		t.Errorf("выше 7 дана ступени нет")
	}
}

// TestSelfDuelSteps — пул «Задачи на вырост» добирается по шагам: ступень
// выше в слабой ветке, та же ступень в другой, затем свой тир; у 7 дана
// ступени выше нет — сразу свой тир.
func TestSelfDuelSteps(t *testing.T) {
	branches := []branchProgressDTO{{Branch: "ssh_sandbox"}, {Branch: "code_judge"}}
	got := describeSteps(selfDuelSteps(viewerLevel{Kyu: 8}, branches))
	want := []string{
		"ssh_sandbox/k7", "code_judge/k7", "ssh_sandbox/k6", "code_judge/k6",
		"ssh_sandbox/k8", "code_judge/k8", "ssh_sandbox/k9", "code_judge/k9", "ssh_sandbox/k10", "code_judge/k10",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("8 кю: шаги %v, ожидали %v", got, want)
	}
	// 1 кю без дана: выше — 1 и 2 дан.
	got = describeSteps(selfDuelSteps(viewerLevel{Kyu: 1}, branches[:1]))
	want = []string{"ssh_sandbox/d1", "ssh_sandbox/d2", "ssh_sandbox/k1", "ssh_sandbox/k2", "ssh_sandbox/k3",
		"ssh_sandbox/k4", "ssh_sandbox/k5", "ssh_sandbox/k6", "ssh_sandbox/k7", "ssh_sandbox/k8", "ssh_sandbox/k9", "ssh_sandbox/k10"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("1 кю: шаги %v, ожидали %v", got, want)
	}
	// 7 дан: выше ступени нет — свой тир, затем ниже.
	seven := 7
	got = describeSteps(selfDuelSteps(viewerLevel{Kyu: 1, Dan: &seven}, branches[:1]))
	if got[0] != "ssh_sandbox/d7" || got[1] != "ssh_sandbox/d6" || got[6] != "ssh_sandbox/d1" || got[7] != "ssh_sandbox/k1" {
		t.Fatalf("7 дан: шаги %v", got)
	}
}

func describeSteps(steps []selfDuelStep) []string {
	out := make([]string, len(steps))
	for i, s := range steps {
		if s.kyu != nil {
			out[i] = fmt.Sprintf("%s/k%d", s.branch, *s.kyu)
		} else {
			out[i] = fmt.Sprintf("%s/d%d", s.branch, *s.dan)
		}
	}
	return out
}
