package apifox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Service is the single service bound to the frontend.
type Service struct {
	store     *Store
	client    *http.Client
	unsaved   atomic.Bool
	forceQuit atomic.Bool
	uploadMu  sync.Mutex // serializes private attachment staging and quota checks
}

func NewService() (*Service, error) {
	st, err := NewStore()
	if err != nil {
		return nil, err
	}
	return &Service{
		store:  st,
		client: &http.Client{},
	}, nil
}

// ---- Project / Environment CRUD ----

func (s *Service) GetProject() (Project, error) {
	return s.store.Load()
}

func (s *Service) SaveProject(p Project) error {
	return s.store.Save(p)
}

func (s *Service) ResetProject() (Project, error) {
	return s.store.Reset()
}

// StoragePath is the stable legacy workspace path, not the active project's file.
// Its directory owns the workspace-global mock.json and export protection boundary.
func (s *Service) StoragePath() string {
	return s.store.Path()
}

// ---- Variable substitution ----

var varRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_\-.]+)\s*\}\}`)

func envMap(p Project) map[string]string {
	m := map[string]string{}
	for _, e := range p.Environments {
		if e.ID != p.ActiveEnvID {
			continue
		}
		for _, v := range e.Variables {
			if v.Enabled {
				m[v.Key] = v.Value
			}
		}
	}
	return m
}

func sub(in string, vars map[string]string) string {
	return varRe.ReplaceAllStringFunc(in, func(m string) string {
		key := varRe.FindStringSubmatch(m)[1]
		if val, ok := vars[key]; ok {
			return val
		}
		return m
	})
}

// ---- Request execution ----

// RequestResult is returned to the UI after sending.
type RequestResult struct {
	Cancelled      bool              `json:"cancelled"`
	OK             bool              `json:"ok"`
	Error          string            `json:"error,omitempty"`
	StatusCode     int               `json:"statusCode"`
	StatusText     string            `json:"statusText"`
	DurationMs     int64             `json:"durationMs"`
	SizeBytes      int64             `json:"sizeBytes"`
	Headers        map[string]string `json:"headers"`
	Body           string            `json:"body"`
	ResolvedURL    string            `json:"resolvedUrl"`
	Method         string            `json:"method"`
	RequestHeaders map[string]string `json:"requestHeaders"`
	RequestBody    string            `json:"requestBody,omitempty"`
}

func (s *Service) SendRequest(req Request) RequestResult {
	proj, err := s.store.Load()
	if err != nil {
		return RequestResult{Error: "load project: " + err.Error()}
	}
	return s.do(req, envMap(proj))
}

// SendRequestContext is the cancellable Wails binding. Context is injected by Wails.
func (s *Service) SendRequestContext(ctx context.Context, req Request) RequestResult {
	proj, err := s.store.Load()
	if err != nil {
		return RequestResult{Error: "加载项目失败: " + err.Error()}
	}
	return s.doContext(ctx, req, envMap(proj))
}

func (s *Service) do(req Request, vars map[string]string) RequestResult {
	return s.doContext(context.Background(), req, vars)
}

func (s *Service) doContext(ctx context.Context, req Request, vars map[string]string) RequestResult {
	res := RequestResult{Headers: map[string]string{}, RequestHeaders: map[string]string{}}
	start := time.Now()
	if req.TimeoutMs < 0 || req.TimeoutMs > 120000 {
		res.Error = "超时必须在 0–120000 毫秒范围"
		return res
	}
	timeout := req.TimeoutMs
	if timeout == 0 {
		timeout = 60000
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	httpReq, body, err := prepareRequestWithFiles(ctx, req, vars, s.resolveFormFile)
	if err != nil {
		res.Error = err.Error()
		res.DurationMs = time.Since(start).Milliseconds()
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			res.Cancelled = true
			res.Error = "请求已取消"
			if errors.Is(err, context.DeadlineExceeded) {
				res.Error = "请求超时"
			}
		}
		return res
	}
	res.Method = httpReq.Method
	res.ResolvedURL = httpReq.URL.String()
	res.RequestBody = body
	for k, v := range httpReq.Header {
		res.RequestHeaders[k] = strings.Join(v, ", ")
	}
	client := s.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		res.DurationMs = time.Since(start).Milliseconds()
		if ctx.Err() == context.Canceled {
			res.Cancelled = true
			res.Error = "请求已取消"
		} else if ctx.Err() == context.DeadlineExceeded {
			res.Error = "请求超时"
		} else {
			res.Error = "请求失败: " + err.Error()
		}
		return res
	}
	defer resp.Body.Close()
	res.StatusCode = resp.StatusCode
	res.StatusText = http.StatusText(resp.StatusCode)
	for k, v := range resp.Header {
		res.Headers[k] = strings.Join(v, ", ")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	res.DurationMs = time.Since(start).Milliseconds()
	if err != nil {
		if ctx.Err() == context.Canceled {
			res.Cancelled = true
			res.Error = "请求已取消"
		} else if ctx.Err() == context.DeadlineExceeded {
			res.Error = "请求超时"
		} else {
			res.Error = "读取响应失败: " + err.Error()
		}
		return res
	}
	if len(data) > 8<<20 {
		res.Error = "响应超过 8 MiB 限制，未完整读取"
		return res
	}
	res.SizeBytes = int64(len(data))
	res.Body = string(data)
	res.OK = true
	return res
}

func buildQuery(params []KV, vars map[string]string) string {
	vals := url.Values{}
	for _, kv := range params {
		if kv.Enabled && kv.Key != "" {
			vals.Add(sub(kv.Key, vars), sub(kv.Value, vars))
		}
	}
	if len(vals) == 0 {
		return ""
	}
	return vals.Encode()
}

// Preview returns the fully resolved request without sending (for UI confirm).
func (s *Service) Preview(req Request) RequestResult {
	var proj Project
	if s.store != nil {
		var err error
		proj, err = s.store.Load()
		if err != nil {
			return RequestResult{Error: err.Error()}
		}
	}
	built, body, err := prepareRequestWithFiles(context.Background(), req, envMap(proj), s.resolveFormFile)
	if err != nil {
		return RequestResult{Error: err.Error()}
	}
	if built.Body != nil {
		defer built.Body.Close()
	}
	headers := map[string]string{}
	for k, v := range built.Header {
		headers[k] = strings.Join(v, ", ")
	}
	return RequestResult{OK: true, ResolvedURL: built.URL.String(), Method: built.Method, RequestBody: body, RequestHeaders: headers}
}

// Health is a trivial bind used to verify wiring.
func (s *Service) Ping() string {
	return fmt.Sprintf("apifox-wails ok @ %s", time.Now().Format(time.RFC3339))
}
