package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// dashRow is one content type on the dashboard, counted the way its list counts for the viewer.
type dashRow struct {
	Name      string
	Singleton bool
	Type      string
	Total     int
	Published int
	Draft     int
	List      string
	New       string
	CanCreate bool
	Recent    []recentChange
	Waiting   []recentChange
}

// recentChange is one lately written record.
type recentChange struct {
	Type, Title, Href, By string
	At                    time.Time
}

// dashboardView is the admin home: the types the viewer may read, with their counts and shortcuts.
type dashboardView struct {
	Login     string
	Rows      []dashRow
	Total     int
	Published int
	Draft     int
	Recent    []recentChange
	Waiting   []recentChange
}

// dashboard shows the counts of every type the viewer may read. A count uses the viewer's own
// scope and the same status rule as the list, so the numbers match the list pages.
func (h *handler) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	v := dashboardView{Login: s.user.Login}
	for _, typ := range slices.Sorted(slices.Values(h.data.TypeNames())) {
		row, ok, err := h.dashRow(ctx, s, typ)
		if err != nil {
			h.fail(w, r, "", err)
			return
		}
		if ok {
			v.Rows = append(v.Rows, row)
			v.Total += row.Total
			v.Published += row.Published
			v.Draft += row.Draft
			v.Recent = append(v.Recent, row.Recent...)
			v.Waiting = append(v.Waiting, row.Waiting...)
		}
	}
	slices.SortStableFunc(v.Recent, func(a, b recentChange) int { return b.At.Compare(a.At) })
	v.Recent = v.Recent[:min(len(v.Recent), 10)]
	h.page(w, r, http.StatusOK, "Overview", "home", dashboardBody(v))
}

// dashRow counts one type for the viewer. ok is false when the viewer may not read the type.
func (h *handler) dashRow(ctx context.Context, s session, typ string) (dashRow, bool, error) {
	t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
		return dashRow{}, false, nil
	}
	if err != nil {
		return dashRow{}, false, err
	}
	c, err := h.data.Count(ctx, typ, false, ownedBy(t))
	if err != nil {
		return dashRow{}, false, fmt.Errorf("count %s: %w", typ, err)
	}
	canCreate, err := h.canCreate(ctx, t)
	if err != nil {
		return dashRow{}, false, err
	}
	var recent []recentChange
	for _, rec := range c.Recent {
		recent = append(recent, recentChange{
			Type: h.typeName(typ), Title: label(t.coll, rec, t.rules), Href: "/admin/" + typ + "/" + rec.ID,
			By: rec.UpdatedBy, At: *rec.UpdatedAt,
		})
	}
	var waiting []recentChange
	for _, rec := range c.Waiting {
		waiting = append(waiting, recentChange{
			Type: h.typeName(typ), Title: label(t.coll, rec, t.rules), Href: "/admin/" + typ + "/" + rec.ID,
			By: strings.Join(rec.Review.RequestedBy, ", "), At: rec.Review.At,
		})
	}
	return dashRow{
		Recent: recent, Waiting: waiting,
		Type: typ, Name: h.typeName(typ), Singleton: t.coll.Singleton, Total: c.Total, Published: c.Published, Draft: c.Draft,
		List: "/admin/" + typ, New: "/admin/" + typ + "/new", CanCreate: canCreate,
	}, true, nil
}
