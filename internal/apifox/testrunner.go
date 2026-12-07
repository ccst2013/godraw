package apifox

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// RunScenario is the non-cancellable entry kept for tests and back-compat.
func (s *Service) RunScenario(sc TestScenario) ScenarioReport {
	return s.RunScenarioContext(context.Background(), sc)
}

// RunScenarioContext executes steps in order. It stops on load error, honours
// StopOnFailure, supports cancellation, and records skipped/cancelled states.
// Assertion Expected values are resolved against runtime variables before checks.
func (s *Service) RunScenarioContext(ctx context.Context, sc TestScenario) ScenarioReport {
	rep := ScenarioReport{ScenarioName: sc.Name}
	start := time.Now()
	proj, err := s.store.Load()
	if err != nil {
		rep.Error = "加载项目失败，未执行任何步骤: " + err.Error()
		rep.TotalMs = time.Since(start).Milliseconds()
		return rep
	}
	vars := envMap(proj)
	failed := false
	for i, step := range sc.Steps {
		if ctx.Err() != nil {
			rep.Cancelled = true
			for _, rest := range sc.Steps[i:] {
				rep.Steps = append(rep.Steps, StepResult{Name: rest.Name, State: "skipped", Assertions: []AssertResult{}})
				rep.SkippedCount++
			}
			break
		}
		if sc.StopOnFailure && failed {
			rep.Steps = append(rep.Steps, StepResult{Name: step.Name, State: "skipped", Assertions: []AssertResult{}})
			rep.SkippedCount++
			continue
		}
		res := s.doContext(ctx, step.Request, vars)
		sr := StepResult{Name: step.Name, StatusCode: res.StatusCode, DurationMs: res.DurationMs, Extracted: map[string]string{}, Assertions: []AssertResult{}}
		if res.Error != "" {
			sr.Error = res.Error
		}
		for _, ex := range step.Extractors {
			if val, ok := extractValue(ex, res); ok {
				vars[ex.Var] = val
				sr.Extracted[ex.Var] = val
			}
		}
		allPass := res.Error == ""
		for _, a := range step.Assertions {
			resolved := a
			resolved.Expected = sub(a.Expected, vars)
			ar := evalAssertion(resolved, res)
			sr.Assertions = append(sr.Assertions, ar)
			if !ar.Passed {
				allPass = false
			}
		}
		sr.Passed = allPass
		switch {
		case res.Cancelled:
			sr.State = "cancelled"
			rep.Cancelled = true
		case allPass:
			sr.State = "passed"
			rep.PassCount++
		default:
			sr.State = "failed"
			rep.FailCount++
			failed = true
		}
		rep.Steps = append(rep.Steps, sr)
		if res.Cancelled {
			for _, rest := range sc.Steps[i+1:] {
				rep.Steps = append(rep.Steps, StepResult{Name: rest.Name, State: "skipped", Assertions: []AssertResult{}})
				rep.SkippedCount++
			}
			break
		}
	}
	rep.TotalMs = time.Since(start).Milliseconds()
	rep.Passed = rep.Error == "" && !rep.Cancelled && rep.FailCount == 0 && rep.PassCount > 0
	return rep
}

// extractValue pulls a value from a response per extractor config.
func extractValue(ex Extractor, res RequestResult) (string, bool) {
	switch ex.Source {
	case "status":
		return strconv.Itoa(res.StatusCode), true
	case "body":
		return res.Body, true
	case "header":
		return lookupHeader(res.Headers, ex.Expr)
	case "json":
		return jsonPath(res.Body, ex.Expr)
	}
	return "", false
}

// evalAssertion checks one assertion. "exists" tests path/header presence, not a
// non-empty value, so an existing empty-string field passes.
func evalAssertion(a Assertion, res RequestResult) AssertResult {
	ar := AssertResult{Text: describeAssertion(a)}
	var actual string
	var exists bool
	switch a.Type {
	case "status":
		actual, exists = strconv.Itoa(res.StatusCode), true
	case "time":
		actual, exists = strconv.FormatInt(res.DurationMs, 10), true
	case "body_contains":
		ar.Actual = truncate(res.Body, 80)
		ar.Passed = strings.Contains(res.Body, a.Expected)
		return ar
	case "json":
		v, ok := jsonPath(res.Body, a.Expr)
		actual, exists = v, ok
		if !ok && a.Op != "exists" {
			ar.Actual = "(路径不存在)"
			return ar
		}
	case "header":
		v, ok := lookupHeader(res.Headers, a.Expr)
		actual, exists = v, ok
		if !ok && a.Op != "exists" {
			ar.Actual = "(头不存在)"
			return ar
		}
	default:
		return ar
	}
	ar.Actual = actual
	switch a.Op {
	case "exists":
		ar.Passed = exists
	case "equals":
		ar.Passed = actual == a.Expected
	case "contains":
		ar.Passed = strings.Contains(actual, a.Expected)
	case "not_contains":
		ar.Passed = !strings.Contains(actual, a.Expected)
	case "gt":
		ar.Passed = numCmp(actual, a.Expected, func(x, y float64) bool { return x > y })
	case "lt":
		ar.Passed = numCmp(actual, a.Expected, func(x, y float64) bool { return x < y })
	default:
		ar.Passed = actual == a.Expected
	}
	return ar
}

func numCmp(actual, expected string, cmp func(float64, float64) bool) bool {
	a, err1 := strconv.ParseFloat(strings.TrimSpace(actual), 64)
	b, err2 := strconv.ParseFloat(strings.TrimSpace(expected), 64)
	if err1 != nil || err2 != nil {
		return false
	}
	return cmp(a, b)
}

func lookupHeader(h map[string]string, name string) (string, bool) {
	if v, ok := h[name]; ok {
		return v, true
	}
	lower := strings.ToLower(name)
	for k, v := range h {
		if strings.ToLower(k) == lower {
			return v, true
		}
	}
	return "", false
}

// jsonPath walks a dotted path like "data.items[0].id". A malformed index or
// non-numeric subscript fails the lookup instead of silently reading element 0.
func jsonPath(body, path string) (string, bool) {
	if strings.TrimSpace(body) == "" || strings.TrimSpace(path) == "" {
		return "", false
	}
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		return "", false
	}
	segs, ok := splitPath(path)
	if !ok {
		return "", false
	}
	cur := v
	for _, seg := range segs {
		if seg.key != "" {
			m, ok := cur.(map[string]any)
			if !ok {
				return "", false
			}
			cur, ok = m[seg.key]
			if !ok {
				return "", false
			}
		}
		if seg.idx >= 0 {
			arr, ok := cur.([]any)
			if !ok || seg.idx >= len(arr) {
				return "", false
			}
			cur = arr[seg.idx]
		}
	}
	return scalarString(cur), true
}

type pathSeg struct {
	key string
	idx int
}

func splitPath(path string) ([]pathSeg, bool) {
	var segs []pathSeg
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			return nil, false
		}
		brk := strings.Index(part, "[")
		if brk < 0 {
			segs = append(segs, pathSeg{key: part, idx: -1})
			continue
		}
		if brk == 0 {
			return nil, false
		}
		segs = append(segs, pathSeg{key: part[:brk], idx: -1})
		rest := part[brk:]
		for rest != "" {
			if rest[0] != '[' {
				return nil, false
			}
			close := strings.Index(rest, "]")
			if close < 0 {
				return nil, false
			}
			n, err := strconv.Atoi(rest[1:close])
			if err != nil || n < 0 {
				return nil, false
			}
			segs = append(segs, pathSeg{idx: n})
			rest = rest[close+1:]
		}
	}
	return segs, true
}

func scalarString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func describeAssertion(a Assertion) string {
	switch a.Type {
	case "status":
		return fmt.Sprintf("状态码 %s %s", opText(a.Op), a.Expected)
	case "time":
		return fmt.Sprintf("响应时间(ms) %s %s", opText(a.Op), a.Expected)
	case "body_contains":
		return fmt.Sprintf("响应体包含 %q", a.Expected)
	case "json":
		return fmt.Sprintf("JSON %s %s %s", a.Expr, opText(a.Op), a.Expected)
	case "header":
		return fmt.Sprintf("响应头 %s %s %s", a.Expr, opText(a.Op), a.Expected)
	}
	return a.Type
}

func opText(op string) string {
	switch op {
	case "equals":
		return "="
	case "contains":
		return "包含"
	case "not_contains":
		return "不包含"
	case "gt":
		return ">"
	case "lt":
		return "<"
	case "exists":
		return "存在"
	}
	return op
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
