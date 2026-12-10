package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
)

// A session is one round of studying: what was answered, and how long it
// took, for the summary at its end.
type session struct {
	started time.Time
	answers []answer
}

type answer struct {
	rating library.Rating
	taken  time.Duration
}

func (s *session) add(r library.Rating, taken time.Duration) {
	s.answers = append(s.answers, answer{r, min(taken, time.Minute)})
}

// pop forgets the last answer, which was taken back.
func (s *session) pop() {
	if len(s.answers) > 0 {
		s.answers = s.answers[:len(s.answers)-1]
	}
}

func (s *session) ratings() (by [4]int) {
	for _, a := range s.answers {
		if a.rating >= 1 && a.rating <= 4 {
			by[a.rating-1]++
		}
	}
	return by
}

func (s *session) taken() (t time.Duration) {
	for _, a := range s.answers {
		t += a.taken
	}
	return t
}

// 收藏复习
//------------------------------------------------------------------

// Going through the starred cards changes nothing of their schedule: the
// pile is shuffled, a swipe up or right (记得, 简单) takes a card out of
// it, and a swipe left or down (忘了, 模糊) puts it at the bottom, until
// the pile is empty.

var cramPreviews = [4]library.Preview{
	{Rating: library.Again, Label: "等会再看"},
	{Rating: library.Hard, Label: "等会再看"},
	{Rating: library.Good, Label: "这轮过了"},
	{Rating: library.Easy, Label: "这轮过了"},
}

// starredIDs is the starred cards' ids, read once until the cards change.
func (a *app) starredIDs() []int64 {
	if a.starred == nil {
		a.starred = []int64{}
		for _, e := range a.lib.Search(library.Query{Filter: library.StarredCards}) {
			a.starred = append(a.starred, e.Card.ID)
		}
	}
	return a.starred
}

// startCram goes through the starred cards.
func (a *app) startCram() {
	ids := append([]int64(nil), a.starredIDs()...)
	if len(ids) == 0 {
		return
	}
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	a.cram, a.cramTotal, a.cramKnown = ids, len(ids), 0
	a.cramMode = true
	a.deck = library.Deck{Name: "收藏的词"}
	a.session = session{started: time.Now()}
	a.answered = 0
	a.guide, a.guideStart = a.lib.Setting(guideSeen) != "1", time.Time{}
	a.locked = a.lib.Setting(settingLock) == "1"
	if a.nav.Path() != "/study" {
		a.nav.Push("/study")
	}
	a.screen = screenStudy
	a.touring = false
	a.loadCard()
	a.maybeTour()
}

// loadCram shows the card on top of the pile.
func (a *app) loadCram() {
	a.flipped, a.offset, a.leaving, a.cardErr = false, ui.Point{}, 0, ""
	a.shownAt = time.Now()
	a.counts = library.QueueCounts{Review: len(a.cram)}
	if len(a.cram) == 0 {
		a.card = nil
		return
	}
	d, err := a.lib.CardDetail(a.cram[0], time.Now())
	if err != nil {
		// Gone since it was starred: on to the next.
		a.cram = a.cram[1:]
		a.cramTotal--
		a.loadCram()
		return
	}
	a.card = &library.StudyCard{Card: d.Card, Question: d.Question, Answer: d.Answer, Previews: cramPreviews}
	if !a.guide {
		a.playFirst(d.Question.Blocks)
	}
}

func (a *app) commitCram(r library.Rating, taken time.Duration) {
	id := a.cram[0]
	a.cram = a.cram[1:]
	if r == library.Good || r == library.Easy {
		a.cramKnown++
	} else {
		a.cram = append(a.cram, id)
	}
	a.answered++
	a.session.add(r, taken)
	mygo.Haptics.Light()
	a.loadCard()
	if a.card == nil {
		mygo.Haptics.Success()
	}
}

// Done
//------------------------------------------------------------------

// doneView ends a session: a green check that springs in, what the round
// did, counted up, and where to go next.
func (a *app) doneView(c *ui.Context, p palette) {
	// The figures count up from nothing the first frame they show.
	first := !a.doneShown
	if first {
		a.doneShown = true
		c.Invalidate()
	}
	count := func(e ui.Element, key string, to float64) float64 {
		if first {
			return float64(e.Jump(key, 0))
		}
		return float64(e.AnimateTo(key, float32(to), ui.Animation{Duration: 900 * time.Millisecond, Ease: ui.EaseOut}))
	}
	title, line := "今天没有了", "这个牌组今天的词都刷过了"
	switch {
	case a.cramMode && a.answered > 0:
		title, line = "收藏的词过完了", fmt.Sprintf("%d 个词，全都记住了", a.cramTotal)
	case a.answered > 0:
		title, line = "这一轮刷完了", "今天的词都刷过了，明天见"
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(36, 0, 24, 0).AlignItems(ui.Center).Children(func() {
			ui.Box(c.Key("done-check")).Size(84, 84).Radius(42).Center().Background(p.accent).
				Transition(ui.ElementTransition{Enter: &ui.Motion{Scale: 0.3, Opacity: 0}, Animation: &ui.Bouncy}).
				Children(func() {
					ui.Row(c).TextColor(p.onAccent).Children(func() { ui.Icon(c, iconCheck).Size(40, 40) })
				})
			ui.Text(c, title).FontSize(24).FontWeight(700).LetterSpacing(-0.4).Margin(18, 0, 0, 0)
			ui.Text(c, line).FontSize(14).TextColor(p.sub).Margin(6, 0, 0, 0)
		})
		if a.answered > 0 {
			a.summaryCard(c, p, count)
		}
		ui.Column(c).AlignItems(ui.Center).Gap(10).Margin(22, 0, 0, 0).Children(func() {
			if primary(c.Key("done-back"), nil, "回到首页", p).Clicked() {
				a.back()
			}
			if n := len(a.starredIDs()); n > 0 {
				label := fmt.Sprintf("复习收藏的 %d 个词", n)
				if a.cramMode {
					label = "再过一遍收藏的词"
				}
				if soft(c.Key("done-cram"), iconStar, label, "", p).Clicked() {
					a.startCram()
				}
			}
		})
	})
}

// summaryCard is the round's figures on a gray card: how many words and
// how long, and the answers as one bar in their swipes' colours.
func (a *app) summaryCard(c *ui.Context, p palette, count func(ui.Element, string, float64) float64) {
	by := a.session.ratings()
	minutes := a.session.taken().Minutes()
	card(c, p).Padding(18, 18, 18, 18).Margin(26, 0, 0, 0).
		Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 18, Opacity: 0}, Animation: &ui.Animation{Spring: ui.SpringOptions{Bounce: 0.1}, Delay: 120 * time.Millisecond}}).
		Children(func() {
			ui.Row(c).AlignItems(ui.End).Children(func() {
				n := ui.Row(c).AlignItems(ui.Baseline).Gap(4).Grow(1)
				v := count(n, "n", float64(a.answered))
				n.Children(func() {
					ui.Textf(c, "%d", int(math.Round(v))).Font(pixel).FontSize(40).LineHeight(1.1)
					ui.Text(c, "个词").FontSize(14).FontWeight(500).TextColor(p.subtle)
				})
				t := ui.Column(c).AlignItems(ui.End).Gap(2)
				m := count(t, "m", minutes)
				t.Children(func() {
					ui.Text(c, minutesText(m)).FontSize(17).FontWeight(700).FontFeatures("tnum")
					ui.Text(c, "用时").FontSize(12).TextColor(p.sub)
				})
			})
			ui.Row(c).Gap(3.3).Margin(16, 0, 0, 0).Children(func() {
				for _, r := range []library.Rating{library.Good, library.Easy, library.Hard, library.Again} {
					n := by[r-1]
					if n == 0 {
						continue
					}
					ui.Column(c.Key(int(r))).Grow(float32(n)).Basis(0).MinWidth(40).Children(func() {
						ui.Row(c).Height(28).Radius(8).Background(p.rating(r)).PaddingX(8).AlignItems(ui.Center).Children(func() {
							ui.Textf(c, "%d", n).FontSize(11).FontWeight(700).TextColor(p.onAccent).FontFeatures("tnum")
						})
						ui.Text(c, r.Label()).FontSize(11).TextColor(p.subtle).Margin(6, 0, 0, 2)
					})
				}
			})
			if !a.cramMode {
				if a.doneFor != a.answered+1 {
					a.doneAll, a.doneFor = a.lib.Progress(nil, time.Now()), a.answered+1
				}
				all := a.doneAll
				ui.Textf(c, "今天一共刷了 %d 个 · 连续 %d 天", all.StudiedToday, all.StreakDays).
					FontSize(12.5).TextColor(p.sub).FontFeatures("tnum").Margin(14, 0, 0, 0)
			}
		})
}
