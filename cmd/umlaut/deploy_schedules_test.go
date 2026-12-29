package main

import "testing"

func TestDeploy_EventBridgeRateOneMinuteTargetsWorkerWithSchedulesInput(t *testing.T) {
	doc := loadLambdaTemplate(t)
	rule := propMap(t, doc, "ScheduleRule")
	if rule["ScheduleExpression"] != "rate(1 minute)" {
		t.Errorf("ScheduleRule ScheduleExpression = %v, want rate(1 minute)", rule["ScheduleExpression"])
	}
	targets, ok := rule["Targets"].([]any)
	if !ok || len(targets) != 1 {
		t.Fatalf("ScheduleRule Targets = %v", rule["Targets"])
	}
	target := targets[0].(map[string]any)
	if target["Arn"] != "WorkerFunction.Arn" || target["Input"] != `{"task":"schedules"}` {
		t.Errorf("ScheduleRule target not WorkerFunction with schedules input: %+v", target)
	}

	perm := propMap(t, doc, "ScheduleInvokePermission")
	if perm["Principal"] != "events.amazonaws.com" || perm["FunctionName"] != "WorkerFunction.Arn" {
		t.Errorf("ScheduleInvokePermission not scoped to EventBridge for WorkerFunction: %+v", perm)
	}

	// Worker function needs the public snapshot bucket env and webhook queue URL for post-commit effects.
	wEnv := propMap(t, doc, "WorkerFunction")["Environment"].(map[string]any)["Variables"].(map[string]any)
	if wEnv["UMLAUT_SNAPSHOT_BUCKET"] != "SnapshotBucket" || wEnv["UMLAUT_WEBHOOK_QUEUE_URL"] != "WebhookQueue" {
		t.Errorf("WorkerFunction env missing snapshot bucket or webhook queue URL: %+v", wEnv)
	}
	// IAM: worker role managed policies include the snapshot writer policy, and statement covers content tables.
	wRole := propMap(t, doc, "WorkerRole")
	managed := wRole["ManagedPolicyArns"].([]any)
	foundSnapPolicy := false
	for _, m := range managed {
		if m == "SnapshotWriterPolicyArn" {
			foundSnapPolicy = true
		}
	}
	if !foundSnapPolicy {
		t.Error("WorkerRole ManagedPolicyArns lacks SnapshotWriterPolicyArn")
	}
	stmts := wRole["Policies"].([]any)[0].(map[string]any)["PolicyDocument"].(map[string]any)["Statement"].([]any)
	foundTables := false
	for _, s := range stmts {
		st := s.(map[string]any)
		res, _ := st["Resource"].([]any)
		for _, r := range res {
			if str, ok := r.(string); ok && len(str) > 0 && str[len(str)-1] == '*' {
				foundTables = true
			}
		}
	}
	if !foundTables {
		t.Error("WorkerRole policy resources do not cover collection/schedule tables (TablePrefix_* wildcard)")
	}
}
