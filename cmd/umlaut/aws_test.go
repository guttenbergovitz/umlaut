package main

import (
	"strings"
	"testing"
)

func TestBuildServer_RejectsBothDBAndDynamoDB(t *testing.T) {
	_, _, _, err := buildServer(
		[]string{
			"--schema", "../../contracts/content-types.example.yaml",
			"--db", "umlaut.db",
			"--dynamodb-prefix", "umlt_prod",
		},
		func(string) string { return "" },
	)
	if err == nil || !strings.Contains(err.Error(), "use one of --db and --dynamodb-prefix") {
		t.Fatalf("buildServer error = %v, want mutual exclusion error", err)
	}
}

func TestStoreDescription_DynamoDB(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--dynamodb-prefix", "umlt_dev"}, "DynamoDB with prefix umlt_dev"},
		{[]string{"--dynamodb-prefix=umlt_prod"}, "DynamoDB with prefix umlt_prod"},
		{[]string{"--db", "a.db"}, "SQLite at a.db"},
		{nil, "in memory"},
	}
	for _, tc := range cases {
		if got := storeDescription(tc.args); !strings.Contains(got, tc.want) {
			t.Errorf("storeDescription(%v) = %q, want substring %q", tc.args, got, tc.want)
		}
	}
}
