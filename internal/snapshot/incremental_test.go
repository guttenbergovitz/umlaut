package snapshot_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

type memObj struct {
	body    []byte
	etag    string
	version int64
}

type memVersionedSink struct {
	mu          sync.Mutex
	objects     map[string]memObj
	seq         int
	listCalls   int
	getCalls    int
	putCalls    int
	deleteCalls int
	writtenKeys []string
	onPut       func(key string, s *memVersionedSink)
}

func newMemVersionedSink() *memVersionedSink {
	return &memVersionedSink{objects: make(map[string]memObj)}
}

func (s *memVersionedSink) seed(key string, body []byte, version int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	s.objects[key] = memObj{body: append([]byte(nil), body...), etag: fmt.Sprintf("etag-%d", s.seq), version: version}
}

func (s *memVersionedSink) Put(_ context.Context, key string, body []byte) error {
	s.seed(key, body, 0)
	return nil
}

func (s *memVersionedSink) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	s.deleteCalls++
	return nil
}

func (s *memVersionedSink) List(_ context.Context, prefix string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls++
	var keys []string
	for k := range s.objects {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

func (s *memVersionedSink) GetVersioned(_ context.Context, key string) ([]byte, string, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getCalls++
	o, ok := s.objects[key]
	if !ok {
		return nil, "", 0, snapshot.ErrObjectNotFound
	}
	return append([]byte(nil), o.body...), o.etag, o.version, nil
}

func (s *memVersionedSink) PutVersioned(_ context.Context, key string, body []byte, etag string, version int64) (bool, error) {
	if s.onPut != nil {
		s.onPut(key, s)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.putCalls++
	cur, exists := s.objects[key]
	if etag == "" && exists {
		return false, nil
	}
	if etag != "" && (!exists || cur.etag != etag) {
		return false, nil
	}
	s.seq++
	s.objects[key] = memObj{body: append([]byte(nil), body...), etag: fmt.Sprintf("etag-%d", s.seq), version: version}
	s.writtenKeys = append(s.writtenKeys, key)
	return true, nil
}

func (s *memVersionedSink) DeleteVersioned(_ context.Context, key string, etag string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteCalls++
	cur, exists := s.objects[key]
	if !exists {
		return false, nil
	}
	if etag != "" && cur.etag != etag {
		return false, nil
	}
	delete(s.objects, key)
	return true, nil
}

func (s *memVersionedSink) etagOf(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.objects[key].etag
}

func (s *memVersionedSink) resetCounters() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls, s.getCalls, s.putCalls, s.deleteCalls = 0, 0, 0, 0
	s.writtenKeys = nil
}

func (s *memVersionedSink) has(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.objects[key]
	return ok
}

func localisedModel(t *testing.T) *schema.Model {
	t.Helper()
	model, err := schema.Load([]byte(`
locales:
  default: en
  supported: [en, pl, de]
collections:
  pages:
    localisation:
      mode: fields
      public_fallback: none
    fields:
      title: {type: text, required: true, localized: true}
      author: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func deltaTestRecord(id, title string, translated bool) content.Record {
	rec := content.Record{
		ID:        id,
		Type:      "pages",
		Published: true,
		Data:      map[string]any{"title": title, "author": "Ada"},
	}
	if translated {
		rec.Translations = map[string]map[string]any{"pl": {"title": title + " PL"}}
	}
	return rec
}

func indexIDs(t *testing.T, sink *memVersionedSink, key string) []string {
	t.Helper()
	body, _, _, err := sink.GetVersioned(t.Context(), key)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	var doc struct {
		IDs []string `json:"ids"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decode %s: %v", key, err)
	}
	slices.Sort(doc.IDs)
	return doc.IDs
}

func TestPublisher_ApplyDeltaWritesOnlyAffectedObjectsWithoutListing(t *testing.T) {
	sink := newMemVersionedSink()
	pub := snapshot.New(sink, snapshot.WithModel(localisedModel(t)))
	var live []content.Record
	for i := 0; i < 500; i++ {
		id := fmt.Sprintf("p%03d", i)
		live = append(live, deltaTestRecord(id, fmt.Sprintf("Title %d", i), i == 1))
	}
	if err := pub.Sync(t.Context(), "pages", live); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	otherEtag := sink.etagOf("pages/p002.json")
	sink.resetCounters()

	changed := deltaTestRecord("p001", "Updated", true)
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: changed.ID, Record: &changed, Version: 42}}); err != nil {
		t.Fatalf("ApplyDelta: %v", err)
	}

	if sink.listCalls != 0 {
		t.Fatalf("ApplyDelta called List %d times; want 0", sink.listCalls)
	}
	wantKeys := []string{
		"pages/p001.json", "pages/p001.md", "pages/pl/p001.json", "pages/pl/p001.md",
		"pages/index.json", "manifest.json", "llms.txt",
	}
	gotKeys := slices.Clone(sink.writtenKeys)
	slices.Sort(gotKeys)
	slices.Sort(wantKeys)
	if !slices.Equal(gotKeys, wantKeys) {
		t.Fatalf("written keys = %v, want %v", gotKeys, wantKeys)
	}
	if got := sink.etagOf("pages/p002.json"); got != otherEtag {
		t.Fatalf("unrelated record p002 was rewritten: etag %s -> %s", otherEtag, got)
	}
	ids := indexIDs(t, sink, "pages/index.json")
	if len(ids) != 500 {
		t.Fatalf("index has %d ids, want 500", len(ids))
	}
	body, _, _, err := sink.GetVersioned(t.Context(), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"snapshot_version":1`) || !strings.Contains(string(body), `"pages"`) {
		t.Fatalf("manifest = %s", body)
	}
}

func TestPublisher_ApplyDeltaDeletesRemovedAndStaleLocaleAndRespectsVersions(t *testing.T) {
	sink := newMemVersionedSink()
	pub := snapshot.New(sink, snapshot.WithModel(localisedModel(t)))
	r0 := deltaTestRecord("p001", "One", true)
	r1 := deltaTestRecord("p002", "Two", true)
	if err := pub.Sync(t.Context(), "pages", []content.Record{r0, r1}); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	// Losing the pl translation removes only the pl locale objects; base objects stay.
	noPl := deltaTestRecord("p001", "One", false)
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: noPl.ID, Record: &noPl, Version: 50}}); err != nil {
		t.Fatalf("ApplyDelta locale: %v", err)
	}
	if sink.has("pages/pl/p001.json") || sink.has("pages/pl/p001.md") {
		t.Fatal("stale pl locale objects were not deleted")
	}
	if !sink.has("pages/p001.json") {
		t.Fatal("base object removed together with locale")
	}

	// Newer publish of p002 must not be deleted by a slower, older removal.
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: r1.ID, Record: &r1, Version: 200}}); err != nil {
		t.Fatal(err)
	}
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: r1.ID, Record: nil, Version: 150}}); err != nil {
		t.Fatalf("stale remove: %v", err)
	}
	if !sink.has("pages/p002.json") || !sink.has("pages/pl/p002.json") {
		t.Fatal("stale removal deleted a newer public object")
	}

	// A removal at version 201 removes base and locale objects and drops the ID from the index.
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: r1.ID, Record: nil, Version: 201}}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if sink.has("pages/p002.json") || sink.has("pages/p002.md") || sink.has("pages/pl/p002.json") {
		t.Fatal("removed record still has public objects")
	}
	if got := indexIDs(t, sink, "pages/index.json"); !slices.Equal(got, []string{"p001"}) {
		t.Fatalf("index ids after remove = %v, want [p001]", got)
	}
}

func TestPublisher_ApplyDeltaOlderSlowWriteCannotOverwriteNewerObject(t *testing.T) {
	sink := newMemVersionedSink()
	pub := snapshot.New(sink, snapshot.WithModel(localisedModel(t)))
	rec := deltaTestRecord("p001", "Old", false)
	var once sync.Once
	sink.onPut = func(key string, s *memVersionedSink) {
		if key == "pages/p001.json" {
			once.Do(func() {
				s.seed(key, []byte(`{"id":"p001","type":"pages","data":{"title":"Newer"}}`), 300)
			})
		}
	}
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: rec.ID, Record: &rec, Version: 100}}); err != nil {
		t.Fatalf("ApplyDelta: %v", err)
	}
	body, _, ver, err := sink.GetVersioned(t.Context(), "pages/p001.json")
	if err != nil {
		t.Fatal(err)
	}
	if ver != 300 || !strings.Contains(string(body), "Newer") {
		t.Fatalf("older write overwrote newer object: ver=%d body=%s", ver, body)
	}
}

func TestPublisher_ApplyDeltaIndexConflictRetriesWithoutLosingConcurrentIDs(t *testing.T) {
	sink := newMemVersionedSink()
	pub := snapshot.New(sink, snapshot.WithModel(localisedModel(t)))
	sink.seed("pages/index.json", []byte(`{"type":"pages","count":1,"ids":["existing"]}`), 10)
	var once sync.Once
	sink.onPut = func(key string, s *memVersionedSink) {
		if key == "pages/index.json" {
			once.Do(func() {
				s.seed(key, []byte(`{"type":"pages","count":2,"ids":["concurrent","existing"]}`), 11)
			})
		}
	}
	rec := deltaTestRecord("p001", "One", false)
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: rec.ID, Record: &rec, Version: 100}}); err != nil {
		t.Fatalf("ApplyDelta: %v", err)
	}
	got := indexIDs(t, sink, "pages/index.json")
	if !slices.Equal(got, []string{"concurrent", "existing", "p001"}) {
		t.Fatalf("index ids = %v", got)
	}
}

type s3VersionAPI struct {
	snapshot.S3API
	getOut *s3.GetObjectOutput
	getErr error
	putErr error
	delErr error
	putIn  *s3.PutObjectInput
	delIn  *s3.DeleteObjectInput
	getIn  *s3.GetObjectInput
}

func (a *s3VersionAPI) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	a.getIn = in
	return a.getOut, a.getErr
}

func (a *s3VersionAPI) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	a.putIn = in
	return &s3.PutObjectOutput{}, a.putErr
}

func (a *s3VersionAPI) DeleteObject(_ context.Context, in *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	a.delIn = in
	return &s3.DeleteObjectOutput{}, a.delErr
}

func TestS3Sink_VersionedWritesUseConditionalHeadersAndMetadata(t *testing.T) {
	ctx := t.Context()
	api := &s3VersionAPI{}
	sink := snapshot.S3Sink{API: api, Bucket: "b", Prefix: "snap/"}

	written, err := sink.PutVersioned(ctx, "pages/1.json", []byte(`{}`), "", 1234)
	if err != nil || !written {
		t.Fatalf("PutVersioned create: written=%v err=%v", written, err)
	}
	if got := api.putIn.IfNoneMatch; got == nil || *got != "*" {
		t.Fatalf("IfNoneMatch = %v, want *", got)
	}
	if got := api.putIn.Metadata["snapshot-version"]; got != "1234" {
		t.Fatalf("snapshot-version metadata = %q, want 1234", got)
	}
	if api.putIn.IfMatch != nil {
		t.Fatal("create must not set IfMatch")
	}

	written, err = sink.PutVersioned(ctx, "pages/1.json", []byte(`{}`), "etag-1", 1235)
	if err != nil || !written {
		t.Fatalf("PutVersioned update: written=%v err=%v", written, err)
	}
	if got := api.putIn.IfMatch; got == nil || *got != "etag-1" {
		t.Fatalf("IfMatch = %v, want etag-1", got)
	}
	if api.putIn.IfNoneMatch != nil {
		t.Fatal("update must not set IfNoneMatch")
	}

	api.putErr = &smithy.GenericAPIError{Code: "PreconditionFailed", Message: "ETag mismatch"}
	written, err = sink.PutVersioned(ctx, "pages/1.json", []byte(`{}`), "stale", 1236)
	if err != nil || written {
		t.Fatalf("precondition failure must return (false, nil), got (%v, %v)", written, err)
	}

	api.getErr = &smithy.GenericAPIError{Code: "NoSuchKey", Message: "missing"}
	if _, _, _, err = sink.GetVersioned(ctx, "pages/missing.json"); !errors.Is(err, snapshot.ErrObjectNotFound) {
		t.Fatalf("GetVersioned missing err = %v, want ErrObjectNotFound", err)
	}
	api.getErr = nil
	api.getOut = &s3.GetObjectOutput{
		Body:     io.NopCloser(strings.NewReader(`{"id":"1"}`)),
		ETag:     strPtr(`"abc"`),
		Metadata: map[string]string{"snapshot-version": "77"},
	}
	body, etag, ver, err := sink.GetVersioned(ctx, "pages/1.json")
	if err != nil || string(body) != `{"id":"1"}` || etag != `"abc"` || ver != 77 {
		t.Fatalf("GetVersioned = (%s, %q, %d, %v)", body, etag, ver, err)
	}
	if got := api.getIn.Key; got == nil || *got != "snap/pages/1.json" {
		t.Fatalf("GetObject key = %v", got)
	}

	deleted, err := sink.DeleteVersioned(ctx, "pages/1.json", "etag-1")
	if err != nil || !deleted {
		t.Fatalf("DeleteVersioned: deleted=%v err=%v", deleted, err)
	}
	api.delErr = &smithy.GenericAPIError{Code: "NoSuchKey", Message: "gone"}
	if _, err := sink.DeleteVersioned(ctx, "pages/1.json", "etag-1"); err != nil {
		t.Fatalf("DeleteVersioned missing key err = %v, want nil", err)
	}
}

func TestS3Sink_ApplyDeltaOnLocalStackUsesRealConditionalWrites(t *testing.T) {
	endpoint := os.Getenv("UMLAUT_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_S3_ENDPOINT is not set; start LocalStack (task dev:up) to run the S3 tests")
	}
	cfg, err := awscfg.LoadDefaultConfig(context.Background(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = &endpoint
		o.UsePathStyle = true
	})
	bucket := "umlt-delta-" + strconv.Itoa(os.Getpid())
	ctx := context.Background()
	if _, err = client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &bucket}); err != nil {
		t.Fatalf("create bucket: %v", err)
	}
	t.Cleanup(func() {

		list, lerr := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{Bucket: &bucket})
		if lerr == nil {
			for _, o := range list.Contents {
				_, _ = client.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: &bucket, Key: o.Key})
			}
		}
		_, _ = client.DeleteBucket(context.Background(), &s3.DeleteBucketInput{Bucket: &bucket})
	})

	sink := snapshot.S3Sink{API: client, Bucket: bucket, Prefix: "snap/"}
	if _, _, _, err = sink.GetVersioned(ctx, "pages/index.json"); !errors.Is(err, snapshot.ErrObjectNotFound) {
		t.Fatalf("missing index err = %v", err)
	}
	written, err := sink.PutVersioned(ctx, "pages/a.json", []byte(`{"v":1}`), "", 10)
	if err != nil || !written {
		t.Fatalf("create versioned: %v %v", written, err)
	}
	// Blind create over an existing key must fail its precondition.
	if written, err = sink.PutVersioned(ctx, "pages/a.json", []byte(`{"v":0}`), "", 5); err != nil || written {
		t.Fatalf("IfNoneMatch on existing key = (%v, %v)", written, err)
	}
	_, etag, ver, err := sink.GetVersioned(ctx, "pages/a.json")
	if err != nil || ver != 10 {
		t.Fatalf("GetVersioned = ver %d err %v", ver, err)
	}
	// Wrong ETag must fail without error and leave the object intact.
	if written, err = sink.PutVersioned(ctx, "pages/a.json", []byte(`{"v":2}`), "bogus-etag", 11); err != nil || written {
		t.Fatalf("stale IfMatch = (%v, %v)", written, err)
	}
	if written, err = sink.PutVersioned(ctx, "pages/a.json", []byte(`{"v":2}`), etag, 11); err != nil || !written {
		t.Fatalf("matching IfMatch = (%v, %v)", written, err)
	}

	pub := snapshot.New(sink)
	rec := content.Record{ID: "a", Type: "pages", Published: true, Data: map[string]any{"title": "Hi"}}
	if err = pub.ApplyDelta(ctx, "pages", []content.DeltaChange{{ID: "a", Record: &rec, Version: 20}}); err != nil {
		t.Fatalf("ApplyDelta put: %v", err)
	}
	keys, err := sink.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"manifest.json", "pages/a.json", "pages/a.md", "pages/index.json", "llms.txt"} {
		if !slices.Contains(keys, want) {
			t.Fatalf("missing %s in %v", want, keys)
		}
	}
	if err := pub.ApplyDelta(ctx, "pages", []content.DeltaChange{{ID: "a", Record: nil, Version: 21}}); err != nil {
		t.Fatalf("ApplyDelta remove: %v", err)
	}
	if _, _, _, err := sink.GetVersioned(ctx, "pages/a.json"); !errors.Is(err, snapshot.ErrObjectNotFound) {
		t.Fatalf("removed record still on S3: %v", err)
	}
	// A stale delete after a newer republish must keep the object.
	if err := pub.ApplyDelta(ctx, "pages", []content.DeltaChange{{ID: "a", Record: &rec, Version: 30}}); err != nil {
		t.Fatal(err)
	}
	if err := pub.ApplyDelta(ctx, "pages", []content.DeltaChange{{ID: "a", Record: nil, Version: 25}}); err != nil {
		t.Fatal(err)
	}
	if _, _, ver, err := sink.GetVersioned(ctx, "pages/a.json"); err != nil || ver != 30 {
		t.Fatalf("newer object lost after stale delete: ver=%d err=%v", ver, err)
	}
}

type faultVersionedSink struct {
	inner    snapshot.VersionedSink
	mu       sync.Mutex
	failKey  string
	failOnce bool
}

func (f *faultVersionedSink) Put(ctx context.Context, key string, body []byte) error {
	return f.inner.Put(ctx, key, body)
}

func (f *faultVersionedSink) Delete(ctx context.Context, key string) error {
	return f.inner.Delete(ctx, key)
}

func (f *faultVersionedSink) List(ctx context.Context, prefix string) ([]string, error) {
	return f.inner.List(ctx, prefix)
}

func (f *faultVersionedSink) GetVersioned(ctx context.Context, key string) ([]byte, string, int64, error) {
	return f.inner.GetVersioned(ctx, key)
}

func (f *faultVersionedSink) PutVersioned(ctx context.Context, key string, body []byte, etag string, version int64) (bool, error) {
	f.mu.Lock()
	if f.failKey != "" && key == f.failKey && f.failOnce {
		f.failOnce = false
		f.mu.Unlock()
		return false, errors.New("simulated mid-sync S3 outage")
	}
	f.mu.Unlock()
	return f.inner.PutVersioned(ctx, key, body, etag, version)
}

func (f *faultVersionedSink) DeleteVersioned(ctx context.Context, key string, etag string) (bool, error) {
	return f.inner.DeleteVersioned(ctx, key, etag)
}

func TestApplyDelta_MidSyncFailureLeavesDirtyMarkerAndReconcileConverges(t *testing.T) {
	model := localisedModel(t)
	dir := t.TempDir()
	inner := snapshot.DirSink{Dir: dir}
	faulty := &faultVersionedSink{inner: inner}
	pub := snapshot.New(faulty, snapshot.WithModel(model))
	repo := content.NewMemoryRepository()
	svc := content.NewService(model, repo)
	svc.SetPublisher(pub)

	r1, err := svc.Create(t.Context(), "pages", map[string]any{"title": "First", "author": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := svc.Create(t.Context(), "pages", map[string]any{"title": "Second", "author": "Bob"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(t.Context(), "pages", r1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(t.Context(), "pages", r2.ID); err != nil {
		t.Fatal(err)
	}

	faulty.mu.Lock()
	faulty.failKey = "pages/" + r1.ID + ".md"
	faulty.failOnce = true
	faulty.mu.Unlock()

	if _, err = svc.Update(t.Context(), "pages", r1.ID, map[string]any{"title": "First v2", "author": "Ada"}); err != nil {
		t.Fatal(err)
	}
	pubRes, err := svc.Publish(t.Context(), "pages", r1.ID)
	if err != nil || !pubRes.PublicPending {
		t.Fatalf("Publish during mid-sync failure = (%+v, %v), want PublicPending=true", pubRes, err)
	}
	jobs, err := repo.PendingPublicSync(t.Context(), 10)
	if err != nil || len(jobs) != 1 || jobs[0].ID != r1.ID {
		t.Fatalf("pending markers after mid-sync failure = (%+v, %v), want 1 job for %s", jobs, err, r1.ID)
	}
	if err = svc.ReconcilePublic(t.Context()); err != nil {
		t.Fatalf("ReconcilePublic: %v", err)
	}
	if jobs, err = repo.PendingPublicSync(t.Context(), 10); err != nil || len(jobs) != 0 {
		t.Fatalf("dirty markers remain after reconcile: (%+v, %v)", jobs, err)
	}

	// Compare the live public objects against an independent full Sync reference.
	refDir := t.TempDir()
	refPub := snapshot.New(snapshot.DirSink{Dir: refDir}, snapshot.WithModel(model))
	live1, err := svc.Get(t.Context(), "pages", r1.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	live2, err := svc.Get(t.Context(), "pages", r2.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = refPub.Sync(t.Context(), "pages", []content.Record{live1, live2}); err != nil {
		t.Fatal(err)
	}
	gotKeys, err := snapshot.DirSink{Dir: dir}.List(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	refKeys, err := snapshot.DirSink{Dir: refDir}.List(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(gotKeys)
	slices.Sort(refKeys)
	if !slices.Equal(gotKeys, refKeys) {
		t.Fatalf("key sets differ after reconcile: got %v want %v", gotKeys, refKeys)
	}
	for _, k := range refKeys {
		if strings.HasSuffix(k, "index.json") || k == "manifest.json" || k == "llms.txt" {
			continue
		}
		want, err := os.ReadFile(filepath.Join(refDir, k))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dir, k))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("object %s differs from reference after reconcile", k)
		}
	}
}
