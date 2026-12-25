package support

import (
	"cmp"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/clocktz"
	"app/models"
)

// StatsFilter is the range of days whose new chats the stats cover.
type StatsFilter struct {
	From string `json:"from"`
	To   string `json:"to"`
	Tz   string `json:"tz"`
}

// Stats sums up a set of chats; the averages are seconds (rating 1–5),
// zero when nothing counts towards them.
type Stats struct {
	Chats         int     `json:"chats"`
	Closed        int     `json:"closed"`
	Rated         int     `json:"rated"`
	FirstResponse float64 `json:"first_response"`
	Duration      float64 `json:"duration"`
	Rating        float64 `json:"rating"`
}

// TagCount is how many chats were filed under Tag; "" for none.
type TagCount struct {
	Tag   string `json:"tag"`
	Chats int    `json:"chats"`
}

// countTags is how many chats each category has, the most used first.
func countTags(chats []Conversation) []TagCount {
	by := map[string]int{}
	for _, c := range chats {
		tag := ""
		if c.Tag != nil {
			tag = *c.Tag
		}
		by[tag]++
	}
	rows := make([]TagCount, 0, len(by))
	for tag, n := range by {
		rows = append(rows, TagCount{Tag: tag, Chats: n})
	}
	slices.SortFunc(rows, func(a, b TagCount) int { return cmp.Or(cmp.Compare(b.Chats, a.Chats), cmp.Compare(a.Tag, b.Tag)) })
	return rows
}

type AgentStats struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Stats
}

// tally accumulates Stats one chat at a time.
type tally struct {
	Stats
	responded, response, duration, rating float64
}

func (t *tally) add(c Conversation) {
	t.Chats++
	if c.FirstResponseAt != nil {
		t.responded++
		t.response += c.FirstResponseAt.Sub(c.CreatedAt).Seconds()
	}
	if c.ClosedAt != nil {
		t.Closed++
		t.duration += c.ClosedAt.Sub(c.CreatedAt).Seconds()
	}
	if c.Rating != nil {
		t.Rated++
		t.rating += float64(*c.Rating)
	}
}

func (t *tally) result() Stats {
	s := t.Stats
	s.FirstResponse = avg(t.response, t.responded)
	s.Duration = avg(t.duration, float64(t.Closed))
	s.Rating = avg(t.rating, float64(t.Rated))
	return s
}

func avg(sum, n float64) float64 {
	if n == 0 {
		return 0
	}
	return sum / n
}

// summarize totals chats overall and by the agent holding each.
func summarize(chats []Conversation) (Stats, map[int64]Stats) {
	var all tally
	by := map[int64]*tally{}
	for _, c := range chats {
		all.add(c)
		if c.AgentID == nil {
			continue
		}
		if by[*c.AgentID] == nil {
			by[*c.AgentID] = &tally{}
		}
		by[*c.AgentID].add(c)
	}
	agents := make(map[int64]Stats, len(by))
	for id, t := range by {
		agents[id] = t.result()
	}
	return all.result(), agents
}

// StatsIndex is how the console's support did over a range of days.
func StatsIndex(r *web.Request) *web.Response {
	filter, err := r.Query[StatsFilter]()
	if err != nil {
		return web.Fail(err)
	}
	q, err := clocktz.WhereRange(model.Query[Conversation](), "created_at", clocktz.Parse(filter.Tz), filter.From, filter.To)
	if err != nil {
		return web.Fail(err)
	}
	// shortcut: sums in Go over at most 10000 chats; move to SQL aggregates once a console has more.
	chats, err := q.OrderByDesc("id").Limit(10000).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	total, byAgent := summarize(chats)
	ids := make([]int64, 0, len(byAgent))
	for id := range byAgent {
		ids = append(ids, id)
	}
	users, err := model.Query[models.User]().FindMany(r, ids)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]AgentStats, 0, len(users))
	for _, u := range users {
		rows = append(rows, AgentStats{ID: u.ID, Name: u.Name, Stats: byAgent[u.ID]})
	}
	slices.SortFunc(rows, func(a, b AgentStats) int { return cmp.Compare(b.Chats, a.Chats) })
	return inertia.Render("admin/support/Stats", inertia.Props{
		"filter": filter, "total": total, "agents": rows, "tags": countTags(chats), "capped": len(chats) == 10000,
	})
}

// StatusForm is an agent setting whether new chats may come to them.
type StatusForm struct {
	Status string `json:"status"`
}

func (f *StatusForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.Required, rule.In(StatusAvailable, StatusBusy, StatusOffline)))
}

// StatusUpdate sets the agent's own status; only available agents get new
// chats.
func StatusUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[StatusForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := setAgentStatus(r, authz.User(r).ID, form.Status); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
