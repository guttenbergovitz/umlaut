package main

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The Lambda template and launcher have to pass on every setting the server reads, or the feature
// behind it is silently off in the cloud.
func TestDeploy_LambdaPassesEverySetting(t *testing.T) {
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	deployed := read("../../deploy/lambda.yaml") + read("../../deploy/run.sh")
	notForLambda := map[string]bool{
		"UMLAUT_CATALOGUE":       true, // a development page
		"UMLAUT_TRUSTED_PROXIES": true, // the client address comes from the request context
		"UMLAUT_MEDIA_S3_PREFIX": true, // the stack owns its bucket
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	setting := regexp.MustCompile(`"(UMLAUT_[A-Z0-9_]+)"`)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		for _, m := range setting.FindAllStringSubmatch(read(file), -1) {
			names[m[1]] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if !notForLambda[name] && !strings.Contains(deployed, name) {
			t.Errorf("%s is read by the server but not set by deploy/lambda.yaml or deploy/run.sh", name)
		}
	}
}
