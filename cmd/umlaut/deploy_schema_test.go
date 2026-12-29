package main

import "testing"

func TestDeploy_RuntimeRolesHaveNoTableManagementAndSchemaChangeEnvWired(t *testing.T) {
	doc := loadLambdaTemplate(t)
	for _, roleName := range []string{"Role", "WorkerRole"} {
		roleProps := propMap(t, doc, roleName)
		for _, p := range roleProps["Policies"].([]any) {
			pd := p.(map[string]any)["PolicyDocument"].(map[string]any)
			for _, s := range pd["Statement"].([]any) {
				st := s.(map[string]any)
				switch acts := st["Action"].(type) {
				case string:
					if acts == "dynamodb:CreateTable" || acts == "dynamodb:UpdateTable" || acts == "dynamodb:DeleteTable" {
						t.Errorf("%s policy grants table management action %s; provisioning belongs to schema apply principal only", roleName, acts)
					}
				case []any:
					for _, a := range acts {
						if a == "dynamodb:CreateTable" || a == "dynamodb:UpdateTable" || a == "dynamodb:DeleteTable" {
							t.Errorf("%s policy grants table management action %v", roleName, a)
						}
					}
				}
			}
		}
	}

	params := doc["Parameters"].(map[string]any)
	if _, ok := params["AcceptSchemaChange"]; !ok {
		t.Error("lambda.yaml missing AcceptSchemaChange parameter")
	}
	fnEnv := propMap(t, doc, "Function")["Environment"].(map[string]any)["Variables"].(map[string]any)
	if fnEnv["UMLAUT_ACCEPT_SCHEMA_CHANGE"] != "AcceptSchemaChange" {
		t.Errorf("Function env UMLAUT_ACCEPT_SCHEMA_CHANGE = %v, want !Ref AcceptSchemaChange", fnEnv["UMLAUT_ACCEPT_SCHEMA_CHANGE"])
	}
}
