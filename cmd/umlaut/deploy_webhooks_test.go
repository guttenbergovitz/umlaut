package main

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

func loadLambdaTemplate(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../../deploy/lambda.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse lambda.yaml: %v", err)
	}
	return doc
}

func resMap(t *testing.T, doc map[string]any, name string) map[string]any {
	t.Helper()
	res, ok := doc["Resources"].(map[string]any)[name].(map[string]any)
	if !ok {
		t.Fatalf("lambda.yaml is missing resource %s", name)
	}
	return res
}

func propMap(t *testing.T, doc map[string]any, name string) map[string]any {
	t.Helper()
	p, ok := resMap(t, doc, name)["Properties"].(map[string]any)
	if !ok {
		t.Fatalf("resource %s has no Properties map", name)
	}
	return p
}

func TestDeploy_WebhookSQSQueueDLQAndWorkerFunctionWired(t *testing.T) {
	doc := loadLambdaTemplate(t)

	dlq := propMap(t, doc, "WebhookDLQ")
	if dlq["MessageRetentionPeriod"] == nil {
		t.Error("WebhookDLQ should set MessageRetentionPeriod")
	}
	q := propMap(t, doc, "WebhookQueue")
	redrive, ok := q["RedrivePolicy"].(map[string]any)
	if !ok {
		t.Fatalf("WebhookQueue missing RedrivePolicy: %+v", q)
	}
	if redrive["maxReceiveCount"] == nil || redrive["deadLetterTargetArn"] != "WebhookDLQ.Arn" {
		t.Errorf("WebhookQueue redrive policy not pointing to WebhookDLQ: %+v", redrive)
	}
	visTimeout, ok := q["VisibilityTimeout"].(int)
	if !ok || visTimeout < 30 {
		t.Errorf("WebhookQueue VisibilityTimeout = %v, want >= 30", q["VisibilityTimeout"])
	}

	wf := propMap(t, doc, "WorkerFunction")
	if wf["Handler"] != "worker" {
		t.Errorf("WorkerFunction Handler = %v, want worker", wf["Handler"])
	}
	if layers, exists := wf["Layers"]; exists && layers != nil {
		t.Errorf("WorkerFunction must not include the Lambda Web Adapter layer, got %v", layers)
	}
	envVars := wf["Environment"].(map[string]any)["Variables"].(map[string]any)
	if envVars["AWS_LAMBDA_EXEC_WRAPPER"] != nil {
		t.Error("WorkerFunction must not set AWS_LAMBDA_EXEC_WRAPPER (LWA)")
	}
	if envVars["UMLAUT_DYNAMODB_PREFIX"] == nil || envVars["UMLAUT_WEBHOOKS_PATH"] == nil {
		t.Error("WorkerFunction missing UMLAUT_DYNAMODB_PREFIX or UMLAUT_WEBHOOKS_PATH env")
	}

	esm := propMap(t, doc, "WebhookEventSourceMapping")
	if esm["FunctionName"] != "WorkerFunction.Arn" || esm["EventSourceArn"] != "WebhookQueue.Arn" {
		t.Errorf("EventSourceMapping not linking WorkerFunction and WebhookQueue: %+v", esm)
	}
	types, ok := esm["FunctionResponseTypes"].([]any)
	if !ok || len(types) != 1 || types[0] != "ReportBatchItemFailures" {
		t.Errorf("EventSourceMapping must enable ReportBatchItemFailures: %v", esm["FunctionResponseTypes"])
	}

	// Main HTTP Function gets the queue URL for handoff and SQS SendMessage permission on its role.
	fnEnv := propMap(t, doc, "Function")["Environment"].(map[string]any)["Variables"].(map[string]any)
	if fnEnv["UMLAUT_WEBHOOK_QUEUE_URL"] != "WebhookQueue" {
		t.Errorf("Function UMLAUT_WEBHOOK_QUEUE_URL not wired to WebhookQueue: %v", fnEnv["UMLAUT_WEBHOOK_QUEUE_URL"])
	}
	roleProps := propMap(t, doc, "Role")
	statements := roleProps["Policies"].([]any)[0].(map[string]any)["PolicyDocument"].(map[string]any)["Statement"].([]any)
	foundSend := false
	for _, s := range statements {
		st := s.(map[string]any)
		actions := st["Action"]
		if acts, isList := actions.([]any); isList {
			for _, a := range acts {
				if a == "sqs:SendMessage" {
					foundSend = true
				}
			}
		}
	}
	if !foundSend {
		t.Error("Role policy lacks sqs:SendMessage for webhook queue handoff")
	}
}
