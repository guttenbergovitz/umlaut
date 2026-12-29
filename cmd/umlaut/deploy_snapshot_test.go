package main

import (
	"os"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// S3Sink reads an object before each versioned write (ADR 0070). LocalStack does not enforce IAM, so
// only this test notices a missing action.
func TestDeploy_SnapshotWriterPolicyCoversS3SinkActions(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/public-snapshot.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	actions := flattenStrings(propMap(t, doc, "WriterPolicy")["PolicyDocument"])
	for _, want := range []string{"s3:ListBucket", "s3:GetObject", "s3:PutObject", "s3:DeleteObject"} {
		if !slices.Contains(actions, want) {
			t.Errorf("WriterPolicy lacks %s", want)
		}
	}
}
