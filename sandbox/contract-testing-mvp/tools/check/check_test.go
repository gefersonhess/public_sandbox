package check_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"example.com/contract-tools/check"
)

const provider = `{"service":"stock-service","language":"java","calls":[],"unresolved":[],"provides":[
 {"method":"GET","path":"/stock/{}","source":"A.java:1","response":{"type":"object","nullable":"unknown","properties":{
  "sku":{"type":"string","nullable":"unknown"},
  "count":{"type":"integer","nullable":"no"},
  "note":{"type":"string","nullable":"yes"},
  "state":{"type":"string","nullable":"unknown","enum":["IN","OUT","GONE"]},
  "lines":{"type":"array","nullable":"unknown","items":{"type":"object","nullable":"unknown","properties":{"qty":{"type":"integer","nullable":"no"}}}}}}}]}`

const consumer = `{"service":"shop-service","language":"kotlin","provides":[],"unresolved":[],"calls":[
 {"method":"GET","configKey":"stock.url","path":"/stock/{}","source":"Client.kt:3","response":{"type":"object","nullable":"no","properties":{
  "sku":{"type":"string","nullable":"no","strictNull":true},
  "count":{"type":"number","nullable":"no","strictNull":true},
  "note":{"type":"string","nullable":"no","strictNull":true},
  "state":{"type":"string","nullable":"no","strictNull":true,"strictEnum":true,"enum":["IN","OUT"]},
  "price":{"type":"number","nullable":"no"},
  "lines":{"type":"array","nullable":"no","items":{"type":"object","nullable":"no","properties":{"qty":{"type":"string","nullable":"no"}}}}}}},
 {"method":"GET","configKey":"missing.url","path":"/x","source":"Client.kt:9"}]}`

const allFindings = `[
 {"edge":"S1","field":"lines[].qty","kind":"type-mismatch","severity":"break"},
 {"edge":"S1","field":"note","kind":"nullability","severity":"break"},
 {"edge":"S1","field":"price","kind":"missing-field","severity":"break"},
 {"edge":"S1","field":"sku","kind":"nullability-unknown","severity":"warning"},
 {"edge":"S1","field":"state","kind":"enum-value","severity":"break"},
 {"edge":"S1","field":"state","kind":"nullability-unknown","severity":"warning"}]`

func writeFixture(t *testing.T, expected string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"out/stock-service.json": provider,
		"out/shop-service.json":  consumer,
		"platform/dns.json":      `{"stock.internal":"stock-service"}`,
		"services/shop-service/src/main/resources/application.properties": "# shop\nstock.url=http://stock.internal:8080\n",
		"expected/communication.json":                                     expected,
	}
	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func run(t *testing.T, expected string) check.Result {
	t.Helper()
	res, err := check.Run(writeFixture(t, expected))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestMatchingExpectationsPass(t *testing.T) {
	res := run(t, `{"edges":[{"id":"S1","consumer":"shop-service","provider":"stock-service","method":"GET","path":"/stock/{}","fields":["sku","count","note","state","price","lines"]}],
	 "unresolved":[{"consumer":"shop-service","method":"GET"}],"findings":`+allFindings+`}`)
	if !res.OK() {
		t.Fatalf("want pass, got mismatches:\n%s", strings.Join(res.Mismatches, "\n"))
	}
	if !strings.Contains(res.Markdown(), "Result: PASS") {
		t.Error("report does not say PASS")
	}
}

func TestUnresolvedConfigKeyIsReported(t *testing.T) {
	res := run(t, `{"edges":[],"unresolved":[],"findings":[]}`)
	if len(res.Unresolved) != 1 || !strings.Contains(res.Unresolved[0].Reason, `"missing.url" is not set`) {
		t.Errorf("unresolved = %+v", res.Unresolved)
	}
}

func TestDifferencesFromExpectationsAreFlagged(t *testing.T) {
	res := run(t, `{"edges":[{"id":"S1","consumer":"shop-service","provider":"stock-service","method":"GET","path":"/stock/{}","fields":["sku"]},
	 {"id":"S2","consumer":"shop-service","provider":"stock-service","method":"GET","path":"/gone"}],
	 "unresolved":[],"findings":[{"edge":"S1","field":"sku","kind":"missing-field","severity":"break"}]}`)
	for _, want := range []string{
		"edge S1 fields differ",
		"edge S2 (shop-service -> stock-service GET /gone) was not extracted",
		"unexpected unresolved call reported: shop-service GET",
		"expected finding not reported: S1 sku missing-field break",
		"unexpected finding reported: S1 price missing-field break",
	} {
		if !slices.ContainsFunc(res.Mismatches, func(m string) bool { return strings.Contains(m, want) }) {
			t.Errorf("missing mismatch %q in:\n%s", want, strings.Join(res.Mismatches, "\n"))
		}
	}
	if !strings.Contains(res.Markdown(), "MISMATCH:") {
		t.Error("report does not flag mismatches")
	}
}
