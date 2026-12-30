package goanalyzer_test

import (
	"encoding/json"
	"strings"
	"testing"

	"example.com/contract-tools/contract"
	"example.com/contract-tools/goanalyzer"
)

func analyzeFixture(t *testing.T) contract.Service {
	t.Helper()
	svc, err := goanalyzer.Analyze("testdata/fixture-service")
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func endpoint(t *testing.T, svc contract.Service, method, path string) contract.Endpoint {
	t.Helper()
	for _, ep := range svc.Provides {
		if ep.Method == method && ep.Path == path {
			return ep
		}
	}
	t.Fatalf("endpoint %s %s not found in %+v", method, path, svc.Provides)
	return contract.Endpoint{}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestProviderResponseSchema(t *testing.T) {
	ep := endpoint(t, analyzeFixture(t), "GET", "/widgets/{}")
	want := `{"type":"object","nullable":"no","properties":{` +
		`"color":{"type":"string","nullable":"no","enum":["BLUE","RED"]},` +
		`"count":{"type":"integer","nullable":"yes"},` +
		`"createdAt":{"type":"string","nullable":"no"},` +
		`"id":{"type":"string","nullable":"no"},` +
		`"tags":{"type":"array","nullable":"yes","items":{"type":"string","nullable":"no"}},` +
		`"weight":{"type":"number","nullable":"no"}}}`
	if got := asJSON(t, ep.Response); got != want {
		t.Errorf("response schema\n got %s\nwant %s", got, want)
	}
}

func TestProviderRequestSchema(t *testing.T) {
	ep := endpoint(t, analyzeFixture(t), "POST", "/widgets")
	want := `{"type":"object","nullable":"no","properties":{"color":{"type":"string","nullable":"no","enum":["BLUE","RED"]}}}`
	if got := asJSON(t, ep.Request); got != want {
		t.Errorf("request schema\n got %s\nwant %s", got, want)
	}
}

func TestConsumerCallResolvesConfigKeyPathAndDecodedType(t *testing.T) {
	svc := analyzeFixture(t)
	if len(svc.Calls) != 1 {
		t.Fatalf("want 1 call, got %+v", svc.Calls)
	}
	c := svc.Calls[0]
	if c.Method != "GET" || c.ConfigKey != "REMOTE_URL" || c.Path != "/remotes/{}" {
		t.Errorf("call = %s %s %s, want GET REMOTE_URL /remotes/{}", c.Method, c.ConfigKey, c.Path)
	}
	if got, want := asJSON(t, c.Response), `{"type":"object","nullable":"no","properties":{"name":{"type":"string","nullable":"no"}}}`; got != want {
		t.Errorf("decoded schema\n got %s\nwant %s", got, want)
	}
}

func TestHardcodedURLIsUnresolved(t *testing.T) {
	svc := analyzeFixture(t)
	if len(svc.Unresolved) != 1 || !strings.Contains(svc.Unresolved[0].Reason, "hardcoded URL") {
		t.Errorf("unresolved = %+v, want one hardcoded URL entry", svc.Unresolved)
	}
}
