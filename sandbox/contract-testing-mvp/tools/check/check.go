package check

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"example.com/contract-tools/contract"
)

type Edge struct {
	ID       string   `json:"id"`
	Consumer string   `json:"consumer"`
	Provider string   `json:"provider"`
	Method   string   `json:"method"`
	Path     string   `json:"path"`
	Fields   []string `json:"fields"`
	Source   string   `json:"-"`
}

type Finding struct {
	Edge     string `json:"edge"`
	Field    string `json:"field"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Detail   string `json:"-"`
}

type UnresolvedCall struct {
	Consumer string `json:"consumer"`
	Method   string `json:"method"`
	Reason   string `json:"-"`
	Source   string `json:"-"`
}

type Expected struct {
	Edges      []Edge           `json:"edges"`
	Unresolved []UnresolvedCall `json:"unresolved"`
	Findings   []Finding        `json:"findings"`
}

type Result struct {
	Edges      []Edge
	Unresolved []UnresolvedCall
	Findings   []Finding
	Mismatches []string
}

func (r Result) OK() bool { return len(r.Mismatches) == 0 }

func Run(root string) (Result, error) {
	var res Result
	services, err := loadServices(filepath.Join(root, "out"))
	if err != nil {
		return res, err
	}
	var dns map[string]string
	if err := readJSON(filepath.Join(root, "platform", "dns.json"), &dns); err != nil {
		return res, err
	}
	var expected Expected
	if err := readJSON(filepath.Join(root, "expected", "communication.json"), &expected); err != nil {
		return res, err
	}
	providers := map[string]contract.Service{}
	for _, s := range services {
		providers[s.Service] = s
	}
	for _, s := range services {
		props, err := loadConfig(filepath.Join(root, "services", s.Service))
		if err != nil {
			return res, err
		}
		for _, u := range s.Unresolved {
			res.Unresolved = append(res.Unresolved, UnresolvedCall{Consumer: s.Service, Method: u.Method, Reason: u.Reason, Source: s.Service + "/" + u.Source})
		}
		for _, c := range s.Calls {
			provider, reason := resolve(c.ConfigKey, props, dns)
			if reason != "" {
				res.Unresolved = append(res.Unresolved, UnresolvedCall{Consumer: s.Service, Method: c.Method, Reason: reason, Source: s.Service + "/" + c.Source})
				continue
			}
			edge := Edge{Consumer: s.Service, Provider: provider, Method: c.Method, Path: c.Path, Fields: topFields(c.Response), Source: s.Service + "/" + c.Source}
			edge.ID = expectedID(expected.Edges, edge)
			res.Edges = append(res.Edges, edge)
			ep := findEndpoint(providers[provider], c.Method, c.Path)
			if ep == nil {
				res.Findings = append(res.Findings, Finding{Edge: edge.ID, Field: "-", Kind: "missing-endpoint", Severity: "break", Detail: fmt.Sprintf("%s has no %s %s", provider, c.Method, c.Path)})
				continue
			}
			res.Findings = append(res.Findings, compare(edge.ID, "", c.Response, ep.Response)...)
		}
	}
	res.Mismatches = validate(expected, res)
	return res, nil
}

func loadServices(dir string) ([]contract.Service, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []contract.Service
	for _, p := range paths {
		var s contract.Service
		if err := readJSON(p, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no analyzer output in %s", dir)
	}
	return out, nil
}

func loadConfig(serviceDir string) (map[string]string, error) {
	props := map[string]string{}
	for _, name := range []string{"deploy.properties", filepath.Join("src", "main", "resources", "application.properties")} {
		f, err := os.Open(filepath.Join(serviceDir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
				props[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		err = sc.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	return props, nil
}

func resolve(key string, props, dns map[string]string) (string, string) {
	raw, ok := props[key]
	if !ok {
		return "", fmt.Sprintf("config key %q is not set", key)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Sprintf("config key %q has no host: %q", key, raw)
	}
	svc, ok := dns[u.Hostname()]
	if !ok {
		return "", fmt.Sprintf("host %q is not in platform/dns.json", u.Hostname())
	}
	return svc, ""
}

func findEndpoint(s contract.Service, method, path string) *contract.Endpoint {
	for i := range s.Provides {
		if s.Provides[i].Method == method && s.Provides[i].Path == path {
			return &s.Provides[i]
		}
	}
	return nil
}

func topFields(s *contract.Schema) []string {
	if s == nil {
		return []string{}
	}
	fields := make([]string, 0, len(s.Properties))
	for k := range s.Properties {
		fields = append(fields, k)
	}
	sort.Strings(fields)
	return fields
}

func compare(edge, path string, consumer, provider *contract.Schema) []Finding {
	if consumer == nil {
		return nil
	}
	field := path
	if field == "" {
		field = "(body)"
	}
	if provider == nil {
		return []Finding{{Edge: edge, Field: field, Kind: "missing-field", Severity: "break", Detail: "provider does not return this field"}}
	}
	if !compatibleType(consumer.Type, provider.Type) {
		return []Finding{{Edge: edge, Field: field, Kind: "type-mismatch", Severity: "break", Detail: fmt.Sprintf("consumer %s, provider %s", consumer.Type, provider.Type)}}
	}
	var out []Finding
	if consumer.StrictNull {
		switch provider.Nullable {
		case contract.NullableYes:
			out = append(out, Finding{Edge: edge, Field: field, Kind: "nullability", Severity: "break", Detail: "provider may return null or omit it; consumer requires a value"})
		case contract.NullableUnknown:
			out = append(out, Finding{Edge: edge, Field: field, Kind: "nullability-unknown", Severity: "warning", Detail: "provider nullability unknown; consumer requires a value"})
		}
	}
	if consumer.StrictEnum && len(consumer.Enum) > 0 && len(provider.Enum) > 0 {
		var extra []string
		for _, v := range provider.Enum {
			if !slices.Contains(consumer.Enum, v) {
				extra = append(extra, v)
			}
		}
		if len(extra) > 0 {
			out = append(out, Finding{Edge: edge, Field: field, Kind: "enum-value", Severity: "break", Detail: "consumer rejects provider values " + strings.Join(extra, ", ")})
		}
	}
	names := make([]string, 0, len(consumer.Properties))
	for k := range consumer.Properties {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		child := k
		if path != "" {
			child = path + "." + k
		}
		out = append(out, compare(edge, child, consumer.Properties[k], provider.Properties[k])...)
	}
	if consumer.Items != nil {
		out = append(out, compare(edge, path+"[]", consumer.Items, provider.Items)...)
	}
	return out
}

func compatibleType(consumer, provider string) bool {
	return consumer == provider || consumer == "unknown" || provider == "unknown" || (consumer == "number" && provider == "integer")
}

func expectedID(edges []Edge, e Edge) string {
	for _, x := range edges {
		if x.Consumer == e.Consumer && x.Provider == e.Provider && x.Method == e.Method && x.Path == e.Path {
			return x.ID
		}
	}
	return "NEW:" + e.Consumer + "->" + e.Provider + " " + e.Method + " " + e.Path
}

func validate(expected Expected, res Result) []string {
	var out []string
	actual := map[string]Edge{}
	for _, e := range res.Edges {
		actual[e.ID] = e
	}
	for _, x := range expected.Edges {
		e, ok := actual[x.ID]
		if !ok {
			out = append(out, fmt.Sprintf("edge %s (%s -> %s %s %s) was not extracted", x.ID, x.Consumer, x.Provider, x.Method, x.Path))
			continue
		}
		if !slices.Equal(e.Fields, sorted(x.Fields)) {
			out = append(out, fmt.Sprintf("edge %s fields differ: expected [%s], extracted [%s]", x.ID, strings.Join(sorted(x.Fields), ", "), strings.Join(e.Fields, ", ")))
		}
	}
	for _, e := range res.Edges {
		if strings.HasPrefix(e.ID, "NEW:") {
			out = append(out, fmt.Sprintf("unexpected edge extracted: %s (%s)", strings.TrimPrefix(e.ID, "NEW:"), e.Source))
		}
	}
	out = append(out, diffSets("unresolved call", keysUnresolved(expected.Unresolved), keysUnresolved(res.Unresolved))...)
	out = append(out, diffSets("finding", keysFindings(expected.Findings), keysFindings(res.Findings))...)
	return out
}

func diffSets(label string, expected, actual []string) []string {
	var out []string
	for _, k := range expected {
		if !slices.Contains(actual, k) {
			out = append(out, fmt.Sprintf("expected %s not reported: %s", label, k))
		}
	}
	for _, k := range actual {
		if !slices.Contains(expected, k) {
			out = append(out, fmt.Sprintf("unexpected %s reported: %s", label, k))
		}
	}
	return out
}

func keysUnresolved(us []UnresolvedCall) []string {
	out := make([]string, 0, len(us))
	for _, u := range us {
		out = append(out, u.Consumer+" "+u.Method)
	}
	sort.Strings(out)
	return out
}

func keysFindings(fs []Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s %s %s %s", f.Edge, f.Field, f.Kind, f.Severity))
	}
	sort.Strings(out)
	return out
}

func sorted(s []string) []string {
	c := slices.Clone(s)
	sort.Strings(c)
	return c
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
