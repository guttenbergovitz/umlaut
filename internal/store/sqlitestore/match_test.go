package sqlitestore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	contentschema "github.com/guttenbergovitz/umlaut/internal/schema"
)

// matchFixture builds the same articles in SQLite and in memory, in the same order, so their titles
// line up. Every fourth article is published, and every seventh has no rating, so nulls take part.
func matchFixture(t *testing.T) (sqlSvc, memSvc *content.Service, store *Store, sqlIDs []string) {
	t.Helper()
	sqlSvc, memSvc, store, sqlIDs, _ = matchFixtureIDs(t)
	return sqlSvc, memSvc, store, sqlIDs
}

// matchFixtureIDs is matchFixture, and also returns the memory repository's IDs in the same order.
func matchFixtureIDs(t *testing.T) (sqlSvc, memSvc *content.Service, store *Store, sqlIDs, memIDs []string) {
	t.Helper()
	data, err := os.ReadFile("../../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// Choices are labelled by the title here, so the two repositories' choices can be compared.
	labelled := strings.Replace(string(data), "    name: Articles\n", "    name: Articles\n    label: title\n", 1)
	model, err := contentschema.Load([]byte(labelled))
	if err != nil {
		t.Fatal(err)
	}
	store, err = Open(filepath.Join(t.TempDir(), "match.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.EnsureIndexes(context.Background(), model); err != nil {
		t.Fatal(err)
	}
	sqlSvc = content.NewService(model, store)
	memSvc = content.NewService(model, content.NewMemoryRepository())
	statuses := []string{"draft", "review", "approved"}
	ctx := context.Background()
	for i := 1; i <= 23; i++ {
		fields := map[string]any{"title": fmt.Sprintf("t%02d", i), "status": statuses[i%3]}
		if i%7 != 0 {
			fields["rating"] = float64(i % 5)
		}
		a, err := sqlSvc.Create(ctx, "articles", fields)
		if err != nil {
			t.Fatal(err)
		}
		b, err := memSvc.Create(ctx, "articles", fields)
		if err != nil {
			t.Fatal(err)
		}
		sqlIDs = append(sqlIDs, a.ID)
		memIDs = append(memIDs, b.ID)
		if i%4 == 0 {
			if _, err := sqlSvc.Publish(ctx, "articles", a.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := memSvc.Publish(ctx, "articles", b.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	return sqlSvc, memSvc, store, sqlIDs, memIDs
}

// titlesOf walks every page of a pattern read and returns the titles in order.
func titlesOf(t *testing.T, svc *content.Service, pattern string, equal map[string]string, publicOnly bool) []string {
	t.Helper()
	var out []string
	cursor := ""
	for range 100 {
		page, err := svc.ListPage(context.Background(), "articles", publicOnly, content.ListQuery{
			Pattern: pattern, Equal: equal, Limit: 4, Cursor: cursor,
		})
		if err != nil {
			t.Fatalf("%s %v: %v", pattern, equal, err)
		}
		for _, rec := range page.Items {
			out = append(out, rec.Data["title"].(string))
		}
		if page.NextCursor == "" {
			return out
		}
		cursor = page.NextCursor
	}
	t.Fatal("walk did not end")
	return nil
}

func TestListMatching_SameRowsAsTheMemoryPath(t *testing.T) {
	t.Parallel()
	sqlSvc, memSvc, _, _ := matchFixture(t)
	cases := []struct {
		pattern string
		equal   map[string]string
	}{
		{"all", nil},
		{"by_status", map[string]string{"status": "draft"}},
		{"by_status", map[string]string{"status": "approved"}},
		{"by_rating", nil},
	}
	for _, c := range cases {
		for _, publicOnly := range []bool{false, true} {
			want := titlesOf(t, memSvc, c.pattern, c.equal, publicOnly)
			got := titlesOf(t, sqlSvc, c.pattern, c.equal, publicOnly)
			if len(want) == 0 {
				t.Fatalf("%s %v public=%v matched nothing; the fixture is too small", c.pattern, c.equal, publicOnly)
			}
			// Both walks must hold the same records, each once. Records with equal sort keys may come in a
			// different order, because the two repositories number their IDs differently.
			if !slices.Equal(sortedCopy(got), sortedCopy(want)) {
				t.Errorf("%s %v public=%v: sql %v, mem %v", c.pattern, c.equal, publicOnly, got, want)
			}
			if c.pattern == "by_rating" && !slices.Equal(ratingsOf(got), ratingsOf(want)) {
				t.Errorf("%s public=%v: rating order sql %v, mem %v", c.pattern, publicOnly, ratingsOf(got), ratingsOf(want))
			}
		}
	}
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

// ratingsOf gives the rating of each title in order, as the fixture makes it: i%5, none when i%7 is 0.
func ratingsOf(titles []string) []string {
	out := make([]string, 0, len(titles))
	for _, title := range titles {
		var i int
		_, _ = fmt.Sscanf(title, "t%d", &i)
		if i%7 == 0 {
			out = append(out, "null")
		} else {
			out = append(out, fmt.Sprint(i%5))
		}
	}
	return out
}

func TestListMatching_NullsFirstAscendingAndLastDescending(t *testing.T) {
	t.Parallel()
	_, _, store, ids := matchFixture(t)
	ctx := context.Background()
	walk := func(desc bool) []string {
		var out []string
		var after *content.Record
		for range 100 {
			rows, err := store.ListMatching(ctx, "articles", content.Match{SortField: "rating", Desc: desc, After: after, Limit: 3})
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) == 0 {
				return out
			}
			for _, r := range rows {
				out = append(out, r.ID)
			}
			last := rows[len(rows)-1]
			if len(rows) < 3 {
				return out
			}
			after = &last
		}
		t.Fatal("walk did not end")
		return nil
	}
	// Expected order: rating (nil first when ascending, last when descending), then ID in the same direction.
	rating := func(i int) (float64, bool) { return float64(i % 5), i%7 != 0 }
	type row struct {
		id  string
		val float64
		has bool
	}
	var rows []row
	for i := 1; i <= 23; i++ {
		v, has := rating(i)
		rows = append(rows, row{ids[i-1], v, has})
	}
	for _, desc := range []bool{false, true} {
		slices.SortFunc(rows, func(a, b row) int {
			c := 0
			switch {
			case !a.has && !b.has:
				c = 0
			case !a.has:
				c = -1
			case !b.has:
				c = 1
			case a.val < b.val:
				c = -1
			case a.val > b.val:
				c = 1
			}
			if c == 0 {
				c = strings.Compare(a.id, b.id)
			}
			if desc {
				return -c
			}
			return c
		})
		var want []string
		for _, r := range rows {
			want = append(want, r.id)
		}
		if got := walk(desc); !slices.Equal(got, want) {
			t.Errorf("desc=%v: walk = %v\nwant %v", desc, got, want)
		}
	}
}

func TestListMatching_ReadsThroughAnIndex(t *testing.T) {
	t.Parallel()
	_, _, store, _ := matchFixture(t)
	explain := func(m content.Match) string {
		q, err := buildMatch("articles", m)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := store.db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+q.sql, q.args...)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var plan []string
		for rows.Next() {
			var id, parent, notused int
			var detail string
			if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		return strings.Join(plan, " | ")
	}
	if p := explain(content.Match{Equal: map[string]any{"status": "draft"}, SortField: "id", Limit: 5}); !strings.Contains(p, "umlaut_articles_by_status") {
		t.Errorf("by_status plan = %q, want its index", p)
	}
	if p := explain(content.Match{SortField: "rating", Desc: true, Limit: 5}); !strings.Contains(p, "umlaut_articles_by_rating") {
		t.Errorf("by_rating plan = %q, want its index", p)
	}
}

func TestEnsureIndexes_DropsThePatternsTheModelNoLongerDeclares(t *testing.T) {
	t.Parallel()
	_, _, store, _ := matchFixture(t)
	ctx := context.Background()
	bare, err := contentschema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.EnsureIndexes(ctx, bare); err != nil {
		t.Fatal(err)
	}
	left, err := store.ownIndexes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("indexes left after the patterns were removed: %v", left)
	}
}

func TestListMatching_RefusesNamesThatCannotBeRead(t *testing.T) {
	t.Parallel()
	if _, err := buildMatch("articles", content.Match{Equal: map[string]any{"x'); DROP": "a"}, SortField: "id", Limit: 1}); err == nil {
		t.Fatal("a field name with SQL in it was accepted")
	}
	if _, err := buildMatch("articles", content.Match{SortField: "a b", Limit: 1}); err == nil {
		t.Fatal("a sort field with a space was accepted")
	}
}

// Undeclared and malformed reads are refused before any row is read, on this backend as on the memory one.
func TestListPage_RefusalsAreTheSameOnSQLite(t *testing.T) {
	t.Parallel()
	sqlSvc, memSvc, _, _ := matchFixture(t)
	cases := []content.ListQuery{
		{},
		{Pattern: "nope"},
		{Pattern: "by_status"},
		{Pattern: "by_status", Equal: map[string]string{"status": "archived"}},
		{Pattern: "all", Limit: 500},
		{Pattern: "all", Cursor: "not-a-cursor!!"},
	}
	for _, q := range cases {
		for name, svc := range map[string]*content.Service{"sqlite": sqlSvc, "memory": memSvc} {
			_, err := svc.ListPage(context.Background(), "articles", false, q)
			var qerr *content.QueryError
			if !errors.As(err, &qerr) {
				t.Errorf("%s %+v: error = %v, want QueryError", name, q, err)
			}
		}
	}
}

// Picker choices are the same on both repositories, for the same pattern, filter and cap.
func TestOptions_SameChoicesOnSQLite(t *testing.T) {
	t.Parallel()
	sqlSvc, memSvc, _, sqlIDs, memIDs := matchFixtureIDs(t)
	ctx := context.Background()
	labelsOf := func(svc *content.Service, q content.OptionQuery) []string {
		t.Helper()
		opts, err := svc.Options(ctx, "articles", q)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(opts))
		for _, o := range opts {
			out = append(out, o.Label)
		}
		return out
	}
	cases := []content.OptionQuery{
		{Pattern: "all"},
		{Pattern: "by_status", Equal: map[string]string{"status": "draft"}},
		{Pattern: "by_rating"},
		{Pattern: "by_status", Equal: map[string]string{"status": "draft"}, PublicOnly: true},
		{Pattern: "by_status", Equal: map[string]string{"status": "draft"}, Filter: map[string]any{"title": "t03"}},
	}
	for _, q := range cases {
		want := labelsOf(memSvc, q)
		got := labelsOf(sqlSvc, q)
		if !slices.Equal(sortedCopy(got), sortedCopy(want)) {
			t.Errorf("%+v:\n sql %v\n mem %v", q, got, want)
		}
		if q.Pattern == "by_rating" && !slices.Equal(ratingsOf(got), ratingsOf(want)) {
			t.Errorf("by_rating order: sql %v, mem %v", ratingsOf(got), ratingsOf(want))
		}
	}
	// Pick one record by ID: the same title on both sides.
	pick := func(svc *content.Service, id string) []string {
		return labelsOf(svc, content.OptionQuery{Pattern: "all", ID: id})
	}
	if got, want := pick(sqlSvc, sqlIDs[4]), pick(memSvc, memIDs[4]); !slices.Equal(got, want) || len(got) != 1 {
		t.Errorf("pick by ID: sql %v, mem %v", got, want)
	}
	// A filter that names a pattern field is refused on the same plan as a list.
	if _, err := sqlSvc.Options(ctx, "articles", content.OptionQuery{Pattern: "by_status"}); err == nil {
		t.Error("a picker read with a missing pattern field was accepted")
	}
}
