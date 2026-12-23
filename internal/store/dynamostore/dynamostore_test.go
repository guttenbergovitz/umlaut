package dynamostore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/content"
	contentschema "github.com/guttenbergovitz/umlaut/internal/schema"
)

// newTestStore opens a store on the DynamoDB endpoint named by UMLAUT_DYNAMODB_ENDPOINT (LocalStack in
// development: task dev:up). Without it the tests are skipped, so the build needs no emulator.
func newTestStore(t *testing.T) (*Store, *contentschema.Model) {
	t.Helper()
	endpoint := os.Getenv("UMLAUT_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_DYNAMODB_ENDPOINT is not set; start LocalStack (task dev:up) to run the DynamoDB spike")
	}
	data, err := os.ReadFile("../../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	labelled := strings.Replace(string(data), "    name: Articles\n", "    name: Articles\n    label: title\n", 1)
	// The shared contract also writes a second type; the model needs it for its own table.
	labelled = strings.Replace(labelled, "collections:\n", "collections:\n  pages:\n    name: Pages\n    fields:\n      title:\n        type: text\n", 1)
	model, err := contentschema.Load([]byte(labelled))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	client := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = &endpoint })
	var b [4]byte
	_, _ = rand.Read(b[:])
	store := New(client, "umlt_test_"+hex.EncodeToString(b[:]), model)
	ctx := context.Background()
	if err := store.EnsureTables(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.DeleteTables(context.Background()) })
	return store, model
}

// fixture writes the same articles to DynamoDB and to memory, in the same order: every fourth is
// published, every seventh has no rating.
func fixture(t *testing.T, store *Store, model *contentschema.Model) (dyn, mem *content.Service, dynIDs []string) {
	t.Helper()
	dyn = content.NewService(model, store)
	mem = content.NewService(model, content.NewMemoryRepository())
	ctx := context.Background()
	statuses := []string{"draft", "review", "approved"}
	for i := 1; i <= 23; i++ {
		fields := map[string]any{"title": fmt.Sprintf("t%02d", i), "status": statuses[i%3]}
		if i%7 != 0 {
			fields["rating"] = float64(i % 5)
		}
		a, err := dyn.Create(ctx, "articles", fields)
		if err != nil {
			t.Fatal(err)
		}
		b, err := mem.Create(ctx, "articles", fields)
		if err != nil {
			t.Fatal(err)
		}
		dynIDs = append(dynIDs, a.ID)
		if i%4 == 0 {
			if _, err := dyn.Publish(ctx, "articles", a.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := mem.Publish(ctx, "articles", b.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dyn, mem, dynIDs
}

func walk(t *testing.T, svc *content.Service, pattern string, equal map[string]string, publicOnly bool) []string {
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

func TestDynamo_PatternWalksMatchTheMemoryPath(t *testing.T) {
	store, model := newTestStore(t)
	dyn, mem, _ := fixture(t, store, model)
	cases := []struct {
		pattern string
		equal   map[string]string
	}{
		{"all", nil},
		{"by_status", map[string]string{"status": "draft"}},
		{"by_rating", nil},
	}
	for _, c := range cases {
		for _, publicOnly := range []bool{false, true} {
			want := walk(t, mem, c.pattern, c.equal, publicOnly)
			got := walk(t, dyn, c.pattern, c.equal, publicOnly)
			if len(want) == 0 {
				t.Fatalf("%s %v public=%v matched nothing", c.pattern, c.equal, publicOnly)
			}
			if !slices.Equal(sortedCopy(got), sortedCopy(want)) {
				t.Errorf("%s %v public=%v: dynamo %v, memory %v", c.pattern, c.equal, publicOnly, got, want)
			}
			if c.pattern == "by_rating" && !slices.Equal(ratingsOf(got), ratingsOf(want)) {
				t.Errorf("by_rating public=%v: order dynamo %v, memory %v", publicOnly, ratingsOf(got), ratingsOf(want))
			}
		}
	}
}

func TestDynamo_NullsSortFirstAscendingAndLastDescending(t *testing.T) {
	store, model := newTestStore(t)
	dyn, _, ids := fixture(t, store, model)
	ctx := context.Background()
	for _, desc := range []bool{false, true} {
		var got []string
		var after *content.Record
		for range 100 {
			rows, err := store.ListMatching(ctx, "articles", content.Match{SortField: "rating", Desc: desc, After: after, Limit: 3})
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				got = append(got, r.ID)
			}
			if len(rows) < 3 {
				break
			}
			last := rows[len(rows)-1]
			after = &last
		}
		// Expected: rating with nil first ascending and last descending, then the ID in the same direction.
		type row struct {
			id  string
			val float64
			has bool
		}
		var want []row
		for i := 1; i <= 23; i++ {
			want = append(want, row{ids[i-1], float64(i % 5), i%7 != 0})
		}
		slices.SortFunc(want, func(a, b row) int {
			c := 0
			switch {
			case !a.has && !b.has:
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
		var wantIDs []string
		for _, r := range want {
			wantIDs = append(wantIDs, r.id)
		}
		if !slices.Equal(got, wantIDs) {
			t.Errorf("desc=%v: walk = %v\nwant %v", desc, got, wantIDs)
		}
	}
	_ = dyn
}

func TestDynamo_ReadsWithoutAnIndexAreRefused(t *testing.T) {
	store, model := newTestStore(t)
	fixture(t, store, model)
	_, err := store.ListMatching(context.Background(), "articles", content.Match{
		Equal: map[string]any{"title": "t01"}, SortField: "id", Limit: 5,
	})
	if !errors.Is(err, errNoIndex) {
		t.Fatalf("read on an undeclared field = %v, want errNoIndex", err)
	}
}

func TestDynamo_RecordRoundTrip(t *testing.T) {
	store, model := newTestStore(t)
	ctx := context.Background()
	svc := content.NewService(model, store)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "round", "rating": 4.0, "featured": true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["title"] != "round" || got.Data["rating"] != 4.0 || got.Data["featured"] != true {
		t.Errorf("round trip = %v", got.Data)
	}
	if _, err := store.Get(ctx, "articles", "missing"); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Get(missing) = %v, want ErrNotFound", err)
	}
	if err := store.Delete(ctx, "articles", "missing"); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Delete(missing) = %v, want ErrNotFound", err)
	}
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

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
