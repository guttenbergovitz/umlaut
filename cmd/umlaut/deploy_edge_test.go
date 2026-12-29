package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func flattenStrings(v any) []string {
	var out []string
	switch x := v.(type) {
	case string:
		out = append(out, x)
	case []any:
		for _, item := range x {
			out = append(out, flattenStrings(item)...)
		}
	case map[string]any:
		for _, val := range x {
			out = append(out, flattenStrings(val)...)
		}
	}
	return out
}

func TestDeploy_CloudFrontWAFOriginSecretAndSESAndOIDCConfigured(t *testing.T) {
	doc := loadLambdaTemplate(t)

	// WAF WebACL: CLOUDFRONT scope, Allow default, Common rule group and rate-based rule with VisibilityConfig.
	waf := propMap(t, doc, "WafWebACL")
	if waf["Scope"] != "CLOUDFRONT" {
		t.Errorf("WafWebACL Scope = %v, want CLOUDFRONT", waf["Scope"])
	}
	if waf["DefaultAction"] == nil || waf["VisibilityConfig"] == nil {
		t.Error("WafWebACL needs DefaultAction and VisibilityConfig")
	}
	rules, ok := waf["Rules"].([]any)
	if !ok || len(rules) != 2 {
		t.Fatalf("WafWebACL Rules expected 2 rules (managed common + rate), got %d", len(rules))
	}
	r0 := rules[0].(map[string]any)
	if r0["VisibilityConfig"] == nil {
		t.Error("rule 0 missing VisibilityConfig")
	}
	r1 := rules[1].(map[string]any)
	if r1["Action"] == nil || r1["VisibilityConfig"] == nil {
		t.Fatal("rate rule needs Action Block and VisibilityConfig")
	}
	r1strs := strings.Join(flattenStrings(r1), " ")
	if _, ok := r1["Statement"].(map[string]any)["RateBasedStatement"]; !ok {
		t.Errorf("rule 1 Statement missing RateBasedStatement: %+v", r1["Statement"])
	}
	for _, want := range []string{"POST", "/admin/login", "/api/v1/forms/", "IP"} {
		if !strings.Contains(r1strs, want) {
			t.Errorf("rate rule missing %q (got %s)", want, r1strs)
		}
	}

	// CloudFront distribution for admin edge.
	dist := propMap(t, doc, "EditorDistribution")["DistributionConfig"].(map[string]any)
	if dist["WebACLId"] != "WafWebACL.Arn" {
		t.Errorf("EditorDistribution WebACLId = %v, want !GetAtt WafWebACL.Arn", dist["WebACLId"])
	}
	behavior := dist["DefaultCacheBehavior"].(map[string]any)
	if behavior["CachePolicyId"] != "4135ea2d-6df8-44a3-9df3-4b5a84be39ad" {
		t.Errorf("DefaultCacheBehavior must use CachingDisabled policy id, got %v", behavior["CachePolicyId"])
	}
	// A Function URL answers only to its own domain in Host, so the viewer's Host must not reach it.
	if behavior["OriginRequestPolicyId"] != "b689b0a8-53d0-40ab-baf2-68738e2966ac" {
		t.Errorf("DefaultCacheBehavior must use AllViewerExceptHostHeader, got %v", behavior["OriginRequestPolicyId"])
	}
	if behavior["ViewerProtocolPolicy"] != "redirect-to-https" {
		t.Errorf("ViewerProtocolPolicy = %v", behavior["ViewerProtocolPolicy"])
	}
	origins := dist["Origins"].([]any)
	origin := origins[0].(map[string]any)
	headers := origin["OriginCustomHeaders"].([]any)
	if len(headers) != 1 {
		t.Fatalf("expected 1 OriginCustomHeader, got %d", len(headers))
	}
	hdr := headers[0].(map[string]any)
	if hdr["HeaderName"] != "X-Umlaut-Origin-Secret" {
		t.Errorf("OriginCustomHeader name = %v", hdr["HeaderName"])
	}
	if !strings.Contains(strings.Join(flattenStrings(hdr["HeaderValue"]), " "), "{{resolve:secretsmanager:") {
		t.Errorf("OriginCustomHeader value must use Secrets Manager dynamic reference: %+v", hdr["HeaderValue"])
	}

	// Origin secret resource + env wiring on Function.
	originSec := propMap(t, doc, "OriginVerifySecret")
	if originSec["GenerateSecretString"] == nil {
		t.Error("OriginVerifySecret must generate its value via GenerateSecretString")
	}
	env := propMap(t, doc, "Function")["Environment"].(map[string]any)["Variables"].(map[string]any)
	for _, key := range []string{
		"UMLAUT_ORIGIN_SECRET", "UMLAUT_ADMIN_PASSWORD", "UMLAUT_ADMIN_TOKEN", "UMLAUT_TOTP_KEY",
		"UMLAUT_PREVIEW_SECRET", "UMLAUT_SMTP_URL", "UMLAUT_OIDC_CLIENT_SECRET",
	} {
		strs := strings.Join(flattenStrings(env[key]), " ")
		if !strings.Contains(strs, "{{resolve:secretsmanager:") {
			t.Errorf("env %s must use Secrets Manager dynamic reference, got %+v", key, env[key])
		}
	}
	for _, key := range []string{
		"UMLAUT_OIDC_ISSUER_URL", "UMLAUT_OIDC_CLIENT_ID", "UMLAUT_OIDC_REDIRECT_URL",
		"UMLAUT_OIDC_AUTO_PROVISION", "UMLAUT_OIDC_DEFAULT_ROLE", "UMLAUT_PUBLIC_FORMS_ENABLED", "UMLAUT_SES_REGION",
	} {
		if env[key] == nil {
			t.Errorf("Function env missing %s", key)
		}
	}

	// Outputs point users at CloudFront, not the raw Function URL.
	outputs := doc["Outputs"].(map[string]any)
	adminOut := outputs["AdminUrl"].(map[string]any)
	if val := strings.Join(flattenStrings(adminOut["Value"]), " "); !strings.Contains(val, "EditorDistribution.DomainName") {
		t.Errorf("Outputs.AdminUrl must point at EditorDistribution domain, got %q", val)
	}

	// SES IAM actions scoped to account/region identity ARNs (not "*") on Role.
	roleProps := propMap(t, doc, "Role")
	roleStr := strings.Join(flattenStrings(roleProps["Policies"]), " ")
	if !strings.Contains(roleStr, "ses:SendEmail") || !strings.Contains(roleStr, ":identity/*") {
		t.Error("Role policy must allow ses:SendEmail scoped to SES identity/* ARNs")
	}
}

func TestDeploy_LambdaTemplateAllRefAndGetAttTargetsExist(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/lambda.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := loadLambdaTemplate(t)
	params := map[string]bool{}
	for k := range doc["Parameters"].(map[string]any) {
		params[k] = true
	}
	resources := map[string]bool{}
	for k := range doc["Resources"].(map[string]any) {
		resources[k] = true
	}
	pseudo := map[string]bool{
		"AWS::Region": true, "AWS::AccountId": true, "AWS::Partition": true,
		"AWS::StackName": true, "AWS::StackId": true, "AWS::NotificationARNs": true,
		"AWS::NoValue": true, "AWS::URLSuffix": true,
	}
	text := string(raw)
	for _, m := range regexp.MustCompile(`!Ref\s+([A-Za-z0-9:]+)`).FindAllStringSubmatch(text, -1) {
		name := m[1]
		if !params[name] && !resources[name] && !pseudo[name] {
			t.Errorf("!Ref %s references unknown parameter or resource", name)
		}
	}
	for _, m := range regexp.MustCompile(`!GetAtt\s+([A-Za-z0-9]+)\.`).FindAllStringSubmatch(text, -1) {
		name := m[1]
		if !resources[name] {
			t.Errorf("!GetAtt %s references unknown resource", name)
		}
	}
}
