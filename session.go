package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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
	a.guide.Set(a.lib.Setting(guideSeen) != "1")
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
	a.flipped, a.leaving, a.cardErr = false, 0, ""
	a.offset.Set(ui.Point{})
	a.shown.Set(ui.Point{})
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
	if !a.guide.Peek() {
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
func (a *app) doneView() {
	// The figures count up from nothing as the page shows.
	countUp := func(to float32) *ui.Animated {
		return ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: 900 * time.Millisecond, Value: to, Ease: ui.EaseOut}})
	}
	n, m := countUp(float32(a.answered)), countUp(float32(a.session.taken().Minutes()))
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.live(func(p palette) {
			title, line := "今天没有了", "这个牌组今天的词都刷过了"
			switch {
			case a.cramMode && a.answered > 0:
				title, line = "收藏的词过完了", fmt.Sprintf("%d 个词，全都记住了", a.cramTotal)
			case a.answered > 0:
				title, line = "这一轮刷完了", "今天的词都刷过了，明天见"
			}
			ui.Column().Style(style.Padding(36, 0, 24, 0), style.Align(style.Center)).Children(func() {
				ui.Box().Style(size(84), style.Radius(42), centered, style.Background(p.accent),
					entering(style.Enter(style.Scale(0.3), style.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Bouncy, Pose: true, Opacity: true}))).
					Children(func() {
						ui.Row().Style(style.TextColor(p.onAccent)).Children(func() { ui.Icon(iconCheck).Style(size(40)) })
					})
				ui.Text(title).Style(style.FontSize(24), style.FontWeight(700), style.LetterSpacing(-0.4), style.Margin(18, 0, 0, 0))
				ui.Text(line).Style(style.FontSize(14), style.TextColor(p.sub), style.Margin(6, 0, 0, 0))
			})
			if a.answered > 0 {
				a.summaryCard(p, n, m)
			}
			ui.Column().Style(style.Align(style.Center), style.Gap(10), style.Margin(22, 0, 0, 0)).Children(func() {
				primary(nil, "回到首页", p).OnClick(a.on(a.back))
				if k := len(a.starredIDs()); k > 0 {
					label := fmt.Sprintf("复习收藏的 %d 个词", k)
					if a.cramMode {
						label = "再过一遍收藏的词"
					}
					soft(iconStar, label, "", p).OnClick(a.on(a.startCram))
				}
			})
		})
	})
}

// entering is attrs when the element comes in for the first time, and
// nothing when live makes it again.
func entering(attrs ...style.Attr) style.Attr {
	if stale {
		return style.Of()
	}
	return style.Of(attrs...)
}

// summaryCard is the round's figures on a gray card: how many words and
// how long, and the answers as one bar in their swipes' colours.
func (a *app) summaryCard(p palette, n, m *ui.Animated) {
	by := a.session.ratings()
	card(p).Style(style.Padding(18, 18, 18, 18), style.Margin(26, 0, 0, 0),
		entering(style.Enter(style.Y(18), style.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Bounce: 0.1}, Delay: 120 * time.Millisecond}, Pose: true, Opacity: true}))).
		Children(func() {
			ui.Row().Style(style.Align(style.End)).Children(func() {
				ui.Row().Style(style.Align(style.Baseline), style.Gap(4), style.Grow(1)).Children(func() {
					ui.Text(func() string { return fmt.Sprint(int(math.Round(float64(n.Get())))) }).Style(style.Font(pixel), style.FontSize(40), style.LineHeight(1.1))
					ui.Text("个词").Style(style.FontSize(14), style.FontWeight(500), style.TextColor(p.subtle))
				})
				ui.Column().Style(style.Align(style.End), style.Gap(2)).Children(func() {
					ui.Text(func() string { return minutesText(float64(m.Get())) }).Style(style.FontSize(17), style.FontWeight(700), style.FontFeatures("tnum"))
					ui.Text("用时").Style(style.FontSize(12), style.TextColor(p.sub))
				})
			})
			ui.Row().Style(style.Gap(3.3), style.Margin(16, 0, 0, 0)).Children(func() {
				for _, r := range []library.Rating{library.Good, library.Easy, library.Hard, library.Again} {
					k := by[r-1]
					if k == 0 {
						continue
					}
					ui.Column().Key(int(r)).Style(style.Grow(float32(k)), style.Basis(0), style.MinWidth(40)).Children(func() {
						ui.Row().Style(style.Height(28), style.Radius(8), style.Background(p.rating(r)), style.Padding(0, 8, 0, 8), style.Align(style.Center)).Children(func() {
							ui.Textf("%d", k).Style(style.FontSize(11), style.FontWeight(700), style.TextColor(p.onAccent), style.FontFeatures("tnum"))
						})
						ui.Text(r.Label()).Style(style.FontSize(11), style.TextColor(p.subtle), style.Margin(6, 0, 0, 2))
					})
				}
			})
			if !a.cramMode {
				if a.doneFor != a.answered+1 {
					a.doneAll, a.doneFor = a.lib.Progress(nil, time.Now()), a.answered+1
				}
				all := a.doneAll
				ui.Textf("今天一共刷了 %d 个 · 连续 %d 天", all.StudiedToday, all.StreakDays).
					Style(style.FontSize(12.5), style.TextColor(p.sub), style.FontFeatures("tnum"), style.Margin(14, 0, 0, 0))
			}
		})
}
