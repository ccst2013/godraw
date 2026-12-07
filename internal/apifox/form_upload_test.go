package apifox

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func formUploadTestService(t *testing.T) *Service {
	t.Helper()
	return &Service{store: &Store{path: filepath.Join(t.TempDir(), "project.json")}, client: &http.Client{}}
}
func formUploadTestImport(t *testing.T, s *Service, name, ct string, data []byte) FormFile {
	t.Helper()
	ref, err := s.ImportFormFile(name, ct, base64.StdEncoding.EncodeToString(data))
	if err != nil {
		t.Fatal(err)
	}
	return ref
}
func formUploadTestRequest(ref FormFile) Request {
	return Request{URL: "http://127.0.0.1/", Method: "POST", BodyType: "form-data", FormFields: []KV{{Enabled: true, Key: "attachment", Type: "file", File: &ref}}}
}

func TestFormUploadPrivateCopyRestartAndReferenceOnly(t *testing.T) {
	s := formUploadTestService(t)
	data := []byte("PRIVATE-ATTACHMENT-CONTENT\x00\xff\r\n")
	ref := formUploadTestImport(t, s, `文件 "记录".bin`, "Application/Octet-Stream; X-Test=ok", data)
	if !formFileID.MatchString(ref.ID) || ref.Size != int64(len(data)) || ref.ContentType != "application/octet-stream; x-test=ok" {
		t.Fatalf("reference %+v", ref)
	}
	root := filepath.Join(filepath.Dir(s.store.Path()), "uploads")
	for _, path := range []string{root, filepath.Join(root, ref.ID), filepath.Join(root, ref.ID, "meta.json"), filepath.Join(root, ref.ID, "content.bin")} {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		want := os.FileMode(0600)
		if info.IsDir() {
			want = 0700
		}
		if info.Mode().Perm() != want {
			t.Errorf("mode %s=%v", path, info.Mode())
		}
	}
	p := defaultProject()
	p.Folders = []Folder{{ID: "f", Requests: []Request{formUploadTestRequest(ref)}}}
	p.Scenarios = nil
	if err := s.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(s.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, data) || bytes.Contains(stored, []byte(base64.StdEncoding.EncodeToString(data))) || bytes.Contains(stored, []byte(root)) {
		t.Fatal("file data/path leaked to project")
	}
	restarted := &Service{store: &Store{path: s.store.Path()}}
	got, body, err := restarted.resolveFormFile(context.Background(), ref.ID)
	if err != nil || got != ref || !bytes.Equal(body, data) {
		t.Fatalf("restart: %+v %q %v", got, body, err)
	}
	loaded, err := restarted.GetProject()
	if err != nil {
		t.Fatal(err)
	}
	preview := restarted.Preview(loaded.Folders[0].Requests[0])
	if !preview.OK || strings.Contains(preview.RequestBody, "PRIVATE-ATTACHMENT-CONTENT") || !strings.Contains(preview.RequestBody, "binary omitted") {
		t.Fatalf("preview: %+v", preview)
	}
	// Removing a reference doesn't delete shared attachment bytes.
	loaded.Folders[0].Requests[0].FormFields = nil
	if err := restarted.SaveProject(loaded); err != nil {
		t.Fatal(err)
	}
	if _, _, err := restarted.resolveFormFile(context.Background(), ref.ID); err != nil {
		t.Fatal(err)
	}
}

func TestFormUploadMultipartExactBytesRedirectAndSafePreview(t *testing.T) {
	s := formUploadTestService(t)
	data := append([]byte("NEVER-PREVIEW-THIS-SECRET\x00\r\n"), bytes.Repeat([]byte{0xff, 0x00, 0x10, 0x22, 0x5c}, 127)...)
	ref := formUploadTestImport(t, s, `附件 "一".dat`, "application/x-test; version=1", data)
	empty := formUploadTestImport(t, s, "空.txt", "text/plain; charset=utf-8", nil)
	var calls atomic.Int32
	errCh := make(chan error, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/upload", http.StatusTemporaryRedirect)
			return
		}
		mr, err := r.MultipartReader()
		if err != nil {
			errCh <- err
			http.Error(w, "bad multipart", 400)
			return
		}
		wants := []struct {
			key, name, ct string
			data          []byte
		}{
			{"dup", "", "", []byte("first")},
			{`字段 "x"`, ref.Name, ref.ContentType, data},
			{"dup", "", "", []byte("true")},
			{`字段 "x"`, empty.Name, empty.ContentType, nil},
		}
		for _, want := range wants {
			part, err := mr.NextPart()
			if err != nil {
				errCh <- err
				return
			}
			got, err := io.ReadAll(part)
			if err != nil || part.FormName() != want.key || part.FileName() != want.name || part.Header.Get("Content-Type") != want.ct || !bytes.Equal(got, want.data) {
				errCh <- fmt.Errorf("part key=%q filename=%q ct=%q bytes=%d err=%v", part.FormName(), part.FileName(), part.Header.Get("Content-Type"), len(got), err)
				return
			}
		}
		if _, err := mr.NextPart(); err != io.EOF {
			errCh <- fmt.Errorf("extra part %v", err)
		}
		if r.ContentLength <= int64(len(data)) {
			errCh <- fmt.Errorf("missing content length %d", r.ContentLength)
		}
		w.Write([]byte("ok"))
	}))
	defer server.Close()
	forged := ref
	forged.Name = "/etc/passwd"
	forged.ContentType = "evil\r\nInjected: header"
	forged.Size = -1
	req := Request{URL: server.URL + "/redirect", Method: "POST", BodyType: "form-data", Headers: []KV{{Enabled: true, Key: "Content-Type", Value: "multipart/form-data; boundary=WRONG"}}, FormFields: []KV{
		{Enabled: true, Key: "dup", Value: "first"},
		{Enabled: true, Key: `字段 "x"`, Type: "file", File: &forged, Value: "{{missing}}/not/a/path"},
		{Enabled: true, Key: "dup", Value: "TRUE", Type: "boolean"},
		{Enabled: true, Key: `字段 "x"`, Type: "file", File: &empty},
		{Enabled: false, Key: "disabled", Type: "file", Value: "/etc/passwd"},
	}}
	preview := s.Preview(req)
	if !preview.OK || calls.Load() != 0 || strings.Contains(preview.RequestBody, "NEVER-PREVIEW-THIS-SECRET") || strings.Contains(preview.RequestBody, "/etc/passwd") || !strings.Contains(preview.RequestBody, "binary omitted") {
		t.Fatalf("unsafe/network preview: %+v calls=%d", preview, calls.Load())
	}
	built, safe, err := prepareRequestWithFiles(context.Background(), req, nil, s.resolveFormFile)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := io.ReadAll(built.Body)
	built.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if built.GetBody == nil || built.ContentLength != int64(len(actual)) || bytes.Equal(actual, []byte(safe)) {
		t.Fatal("missing replay/length or preview equals payload")
	}
	replay, err := built.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := io.ReadAll(replay)
	replay.Close()
	if err != nil || !bytes.Equal(actual, replayed) {
		t.Fatal("GetBody mismatch", err)
	}
	_, params, _ := mime.ParseMediaType(built.Header.Get("Content-Type"))
	if params["boundary"] == "WRONG" {
		t.Fatal("caller boundary used")
	}
	result := s.do(req, nil)
	if !result.OK || result.StatusCode != 200 || result.Body != "ok" || calls.Load() != 2 || strings.Contains(result.RequestBody, "NEVER-PREVIEW-THIS-SECRET") {
		t.Fatalf("send: %+v calls=%d", result, calls.Load())
	}
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

func TestFormUploadRejectsNamesMIMEBase64AndReferences(t *testing.T) {
	s := formUploadTestService(t)
	for _, name := range []string{"", ".", "..", "/etc/passwd", `C:\a.txt`, "a/b", "a\x00b", "x\r\nInjected", "a\u0085b", string([]byte{255})} {
		if _, err := s.ImportFormFile(name, "", ""); err == nil {
			t.Errorf("accepted filename %q", name)
		}
	}
	for _, ct := range []string{"text", "text/", "*/plain", "text/plain\r\nX: y", "text/plain; x=\"bad\nvalue\"", "text/plain; charset*=utf-8''%0A"} {
		if _, err := s.ImportFormFile("x", ct, ""); err == nil {
			t.Errorf("accepted MIME %q", ct)
		}
	}
	for _, encoded := range []string{"!", "data:application/octet-stream;base64,AA==", "A===", "AB=="} {
		if _, err := s.ImportFormFile("x", "", encoded); err == nil {
			t.Errorf("accepted base64 %q", encoded)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.store.Path()), "uploads")); !os.IsNotExist(err) {
		t.Fatal("invalid import created files", err)
	}
	ref := formUploadTestImport(t, s, "empty.bin", "", nil)
	for _, id := range []string{"", "../project.json", ref.ID + "/../meta.json", strings.ToUpper(ref.ID), "file-" + strings.Repeat("0", 32), "/etc/passwd"} {
		if _, _, err := s.resolveFormFile(context.Background(), id); err == nil {
			t.Errorf("accepted ID %q", id)
		}
	}
	req := formUploadTestRequest(ref)
	req.BodyType = "form-urlencoded"
	if _, _, err := prepareRequestWithFiles(context.Background(), req, nil, s.resolveFormFile); err == nil {
		t.Fatal("urlencoded accepted file")
	}
	req.BodyType = "form-data"
	if _, _, err := prepareRequest(context.Background(), req, nil); err == nil {
		t.Fatal("no resolver accepted file")
	}
	req.FormFields[0].File = nil
	req.FormFields[0].Value = s.store.Path()
	if r := s.Preview(req); r.OK {
		t.Fatal("Value treated as path")
	}
	req.FormFields[0].Enabled = false
	if r := s.Preview(req); !r.OK {
		t.Fatal("disabled file rejected", r.Error)
	}
	req.FormFields[0].Enabled = true
	req.FormFields[0].File = &ref
	req.FormFields[0].Key = "name\r\nX: evil"
	if r := s.Preview(req); r.OK {
		t.Fatal("header injection accepted")
	}
}

func TestFormUploadRejectsCorruptionAndNonregularStorage(t *testing.T) {
	cases := []string{"missing-meta", "bad-json", "wrong-id", "wrong-size", "negative-size", "oversize-meta", "bad-name", "bad-mime", "trailing-json", "unknown-meta", "missing-data", "large-data", "directory-data", "directory-meta", "symlink-data", "symlink-meta", "symlink-id", "symlink-uploads", "file-uploads"}
	for _, kind := range cases {
		t.Run(kind, func(t *testing.T) {
			s := formUploadTestService(t)
			ref := formUploadTestImport(t, s, "x.bin", "", []byte("saved"))
			uploads := filepath.Join(filepath.Dir(s.store.Path()), "uploads")
			dir := filepath.Join(uploads, ref.ID)
			metaPath, dataPath := filepath.Join(dir, "meta.json"), filepath.Join(dir, "content.bin")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			writeMeta := func(meta FormFile) { b, e := json.Marshal(meta); must(e); must(os.WriteFile(metaPath, b, 0600)) }
			switch kind {
			case "missing-meta":
				must(os.Remove(metaPath))
			case "bad-json":
				must(os.WriteFile(metaPath, []byte("{"), 0600))
			case "wrong-id":
				bad := ref
				bad.ID = "file-" + strings.Repeat("f", 32)
				writeMeta(bad)
			case "wrong-size":
				bad := ref
				bad.Size++
				writeMeta(bad)
			case "negative-size":
				bad := ref
				bad.Size = -1
				writeMeta(bad)
			case "oversize-meta":
				bad := ref
				bad.Size = maxFormFileBytes + 1
				writeMeta(bad)
			case "bad-name":
				bad := ref
				bad.Name = "../secret"
				writeMeta(bad)
			case "bad-mime":
				bad := ref
				bad.ContentType = "x\r\ny"
				writeMeta(bad)
			case "trailing-json":
				b, e := os.ReadFile(metaPath)
				must(e)
				must(os.WriteFile(metaPath, append(b, []byte(" {}")...), 0600))
			case "unknown-meta":
				must(os.WriteFile(metaPath, []byte(`{"path":"/etc/passwd"}`), 0600))
			case "missing-data":
				must(os.Remove(dataPath))
			case "large-data":
				must(os.Truncate(dataPath, maxFormFileBytes+1))
			case "directory-data":
				must(os.Remove(dataPath))
				must(os.Mkdir(dataPath, 0700))
			case "directory-meta":
				must(os.Remove(metaPath))
				must(os.Mkdir(metaPath, 0700))
			case "symlink-data", "symlink-meta":
				path := dataPath
				if kind == "symlink-meta" {
					path = metaPath
				}
				must(os.Rename(path, path+".original"))
				must(os.Symlink(path+".original", path))
			case "symlink-id":
				must(os.Rename(dir, dir+".original"))
				must(os.Symlink(dir+".original", dir))
			case "symlink-uploads":
				must(os.Rename(uploads, uploads+".original"))
				must(os.Symlink(uploads+".original", uploads))
			case "file-uploads":
				must(os.Rename(uploads, uploads+".original"))
				must(os.WriteFile(uploads, []byte("keep"), 0600))
			}
			if _, _, err := s.resolveFormFile(context.Background(), ref.ID); err == nil {
				t.Fatal("accepted corrupted attachment")
			}
			if kind == "symlink-uploads" || kind == "file-uploads" {
				if _, err := s.ImportFormFile("new", "", ""); err == nil {
					t.Fatal("staged through unsafe uploads")
				}
			}
		})
	}
}

func TestFormUploadFileAggregateAndWorkspaceQuota(t *testing.T) {
	s := formUploadTestService(t)
	if _, err := s.ImportFormFile("big.bin", "", base64.StdEncoding.EncodeToString(make([]byte, maxFormFileBytes+1))); err == nil {
		t.Fatal("per-file limit not enforced")
	}
	ref := formUploadTestImport(t, s, "max.bin", "", make([]byte, maxFormFileBytes))
	req := formUploadTestRequest(ref)
	built, _, err := prepareRequestWithFiles(context.Background(), req, nil, s.resolveFormFile)
	if err != nil {
		t.Fatal("exact max file rejected", err)
	}
	if built.ContentLength > maxFormMultipartBytes || built.ContentLength <= maxFormFileBytes {
		t.Fatalf("length %d", built.ContentLength)
	}
	built.Body.Close()
	req.FormFields = append(req.FormFields, req.FormFields[0])
	if _, _, err := prepareRequestWithFiles(context.Background(), req, nil, s.resolveFormFile); err == nil {
		t.Fatal("aggregate not enforced")
	}
	// Sparse orphaned regular bytes count too, including after service restart.
	root := filepath.Join(filepath.Dir(s.store.Path()), "uploads")
	orphan := filepath.Join(root, "orphan.bin")
	f, err := os.OpenFile(orphan, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxFormUploadStorageBytes - maxFormFileBytes - 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	restarted := &Service{store: &Store{path: s.store.Path()}}
	formUploadTestImport(t, restarted, "last-byte", "", []byte{1})
	before, _ := os.ReadDir(root)
	if _, err := restarted.ImportFormFile("over", "", "AA=="); err == nil {
		t.Fatal("workspace quota not enforced")
	}
	after, _ := os.ReadDir(root)
	if len(before) != len(after) {
		t.Fatal("quota failure leaked files")
	}
	formUploadTestImport(t, restarted, "empty-at-quota", "", nil)
	if _, _, err := restarted.resolveFormFile(context.Background(), ref.ID); err != nil {
		t.Fatal("quota failure damaged existing file", err)
	}
}

func TestFormUploadConcurrentQuotaAndCancellation(t *testing.T) {
	s := formUploadTestService(t)
	ref := formUploadTestImport(t, s, "one", "", []byte{1})
	root := filepath.Join(filepath.Dir(s.store.Path()), "uploads")
	f, err := os.OpenFile(filepath.Join(root, "orphan"), os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxFormUploadStorageBytes - 2); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var succeeded atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.ImportFormFile("race", "", "AA=="); err == nil {
				succeeded.Add(1)
			}
		}()
	}
	wg.Wait()
	if succeeded.Load() != 1 {
		t.Fatalf("quota race successes=%d", succeeded.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.resolveFormFile(ctx, ref.ID); !errors.Is(err, context.Canceled) {
		t.Fatal("resolver cancellation", err)
	}
	req := formUploadTestRequest(ref)
	if result := s.doContext(ctx, req, nil); !result.Cancelled || result.OK {
		t.Fatalf("build cancellation %+v", result)
	}
	deadline, cancelDeadline := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelDeadline()
	if result := s.doContext(deadline, req, nil); !result.Cancelled || result.OK {
		t.Fatalf("build deadline %+v", result)
	}
	// Cancellation during resolution must stop before multipart copying or network.
	ctx, cancel = context.WithCancel(context.Background())
	resolver := func(context.Context, string) (FormFile, []byte, error) { cancel(); return ref, []byte{1}, nil }
	if _, _, err := prepareRequestWithFiles(ctx, req, nil, resolver); !errors.Is(err, context.Canceled) {
		t.Fatal("mid-build cancellation", err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	reader := formContextReader{ctx, &formCancelReader{cancel: cancel}}
	if _, err := io.Copy(io.Discard, reader); !errors.Is(err, context.Canceled) {
		t.Fatal("copy cancellation", err)
	}
}

type formCancelReader struct{ cancel context.CancelFunc }

func (r *formCancelReader) Read(p []byte) (int, error) { p[0] = 1; r.cancel(); return 1, nil }

func TestFormUploadMetadataShapeAndExclusiveWrite(t *testing.T) {
	s := formUploadTestService(t)
	ref := formUploadTestImport(t, s, "empty.bin", "", nil)
	valid, _ := json.Marshal(ref)
	for _, data := range []string{
		fmt.Sprintf(`{"id":%q,"name":"empty.bin","contentType":"application/octet-stream"}`, ref.ID),
		strings.Replace(string(valid), `"size":0`, `"size":null`, 1),
		strings.Replace(string(valid), `"size":0`, `"size":0,"size":0`, 1),
		strings.Replace(string(valid), `"size":0`, `"Size":0`, 1),
		string(valid) + ` {}`, `null`, `[]`,
	} {
		if _, err := decodeFormFileMetadata([]byte(data)); err == nil {
			t.Errorf("accepted corrupt metadata %s", data)
		}
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if created, err := writeFormUploadFile(root, "content.bin", []byte("keep")); !created || err != nil {
		t.Fatal(created, err)
	}
	if created, err := writeFormUploadFile(root, "content.bin", []byte("replace")); created || err == nil {
		t.Fatal("claimed ownership of existing file", created, err)
	}
	data, err := root.ReadFile("content.bin")
	if err != nil || string(data) != "keep" {
		t.Fatal("existing data changed", err)
	}
}

func TestFormUploadResolverCancellationWhileStagingLocked(t *testing.T) {
	s := formUploadTestService(t)
	ref := formUploadTestImport(t, s, "old.bin", "", []byte{1})
	s.uploadMu.Lock()
	defer s.uploadMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, _, err := s.resolveFormFile(ctx, ref.ID); done <- err }()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("resolver waited for unrelated staging lock past its deadline")
	}
}
