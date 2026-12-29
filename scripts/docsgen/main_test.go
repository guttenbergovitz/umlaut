package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above working directory")
		}
		dir = parent
	}
}

var beadIDPattern = regexp.MustCompile(`\bumlaut-[a-z0-9]{3}(?:\.[0-9]+)?\b`)

func TestRenderDecisions_IncludesEveryADRFileAndStatus(t *testing.T) {
	root := repoRoot(t)
	out, err := renderDecisions(root)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "documentation", "adr", "[0-9][0-9][0-9][0-9]-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		base := filepath.Base(f)
		if strings.HasPrefix(base, "0000-") {
			continue
		}
		if !strings.Contains(out, "/documentation/adr/"+base+")") {
			t.Errorf("decisions page is missing link to %s", base)
		}
	}
	if !strings.Contains(out, "| Proposed |") {
		t.Error("decisions page does not show Proposed status from the ADR index")
	}
	if strings.Contains(out, "| Unknown |") {
		t.Error("decisions page has an ADR with Unknown status")
	}
	if beadIDPattern.MatchString(out) {
		t.Errorf("decisions page leaks internal bead IDs: %s", beadIDPattern.FindAllString(out, -1))
	}
}

func TestRenderAdrReadme_IncludesEveryADRFile(t *testing.T) {
	root := repoRoot(t)
	out, err := renderAdrReadme(root)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "documentation", "adr", "[0-9][0-9][0-9][0-9]-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		base := filepath.Base(f)
		if strings.HasPrefix(base, "0000-") {
			continue
		}
		if !strings.Contains(out, "| "+base[:4]+" |") {
			t.Errorf("README ADR table missing %s", base)
		}
	}
	if strings.Contains(out, "| Unknown |") {
		t.Error("README ADR table has Unknown status")
	}
}

func TestRenderEndpoints_CoversEveryOpenAPIRouteWithoutADRClutter(t *testing.T) {
	root := repoRoot(t)
	out, err := renderEndpoints(root)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "contracts", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	methods := map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true}
	count := 0
	for p, item := range doc.Paths {
		for m := range item {
			if !methods[strings.ToLower(m)] {
				continue
			}
			count++
			row := "| `" + strings.ToUpper(m) + "` | `" + p + "` |"
			if !strings.Contains(out, row) {
				t.Errorf("endpoints page missing %s %s", strings.ToUpper(m), p)
			}
		}
	}
	if !strings.Contains(out, "`/api/v1/{type}/{id}/preview`") {
		t.Error("endpoints page missing preview route")
	}
	if strings.Contains(out, "(ADR ") {
		t.Error("endpoints page should strip internal ADR references from operation summaries")
	}
	if beadIDPattern.MatchString(out) {
		t.Errorf("endpoints page leaks internal bead IDs: %s", beadIDPattern.FindAllString(out, -1))
	}
}

func TestRenderArchitecture_CopiesOverviewWithoutBeadIDs(t *testing.T) {
	root := repoRoot(t)
	out, err := renderArchitecture(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "---\ntitle: \"Architecture\"") {
		t.Errorf("architecture page missing Hugo front matter: %.80s", out)
	}
	if strings.Count(out, "# Architecture\n") != 0 {
		t.Error("architecture page should not duplicate the H1 rendered by Hugo")
	}
	if !strings.Contains(out, "`internal/richtext`") {
		t.Error("architecture page is missing package rows from overview.md")
	}
	if beadIDPattern.MatchString(out) {
		t.Errorf("architecture page leaks internal bead IDs: %s", beadIDPattern.FindAllString(out, -1))
	}
}

func TestRenderSnapshotReference_CopiesReferenceDoc(t *testing.T) {
	root := repoRoot(t)
	out, err := renderSnapshotReference(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "---\ntitle: \"Snapshot format\"") {
		t.Errorf("snapshot reference page missing front matter: %.80s", out)
	}
	if strings.Contains(out, "# Snapshot format\n") {
		t.Error("snapshot reference page should not duplicate H1 rendered by Hugo")
	}
	if !strings.Contains(out, "snapshot_version") || !strings.Contains(out, "`html`") {
		t.Error("snapshot reference page missing snapshot_version or html map description")
	}
	if beadIDPattern.MatchString(out) {
		t.Errorf("snapshot reference page leaks internal bead IDs: %s", beadIDPattern.FindAllString(out, -1))
	}
}

func TestRenderWebhooksReference_CopiesReferenceDoc(t *testing.T) {
	root := repoRoot(t)
	out, err := renderWebhooksReference(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "---\ntitle: \"Change-notification webhooks\"") {
		t.Errorf("webhooks reference page missing front matter: %.80s", out)
	}
	if strings.Contains(out, "# Change-notification webhooks\n") {
		t.Error("webhooks reference page should not duplicate H1 rendered by Hugo")
	}
	if !strings.Contains(out, "X-Umlaut-Signature") || !strings.Contains(out, "record.published") {
		t.Error("webhooks reference page missing signature header or events")
	}
	if beadIDPattern.MatchString(out) {
		t.Errorf("webhooks reference page leaks internal bead IDs: %s", beadIDPattern.FindAllString(out, -1))
	}
}

func TestRenderScheduledReference_CopiesReferenceDoc(t *testing.T) {
	root := repoRoot(t)
	out, err := renderScheduledReference(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "---\ntitle: \"Scheduled publication\"") {
		t.Errorf("scheduled reference page missing front matter: %.80s", out)
	}
	if strings.Contains(out, "# Scheduled publication and expiry\n") {
		t.Error("scheduled reference page should not duplicate H1 rendered by Hugo")
	}
	if !strings.Contains(out, "pinned_revision") || !strings.Contains(out, "expiry wins") {
		t.Error("scheduled reference page missing pinned revision or expiry-wins description")
	}
	if beadIDPattern.MatchString(out) {
		t.Errorf("scheduled reference page leaks internal bead IDs: %s", beadIDPattern.FindAllString(out, -1))
	}
}
