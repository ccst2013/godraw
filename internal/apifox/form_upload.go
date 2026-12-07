package apifox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFormFileBytes          = 16 << 20
	maxFormAggregateFileBytes = 16 << 20
	maxFormUploadStorageBytes = 128 << 20
	maxFormMultipartBytes     = maxFormAggregateFileBytes + maxFormEncodedBytes // 18 MiB, including overhead
	maxFormFileMetadataBytes  = 16 << 10
)

var formFileID = regexp.MustCompile(`^file-[0-9a-f]{32}$`)

// The resolver accepts only an opaque ID. Renderer-supplied names, sizes, MIME
// and Value are never trusted as file metadata or filesystem paths.
type formFileResolver func(context.Context, string) (FormFile, []byte, error)

func validateFormFileName(name string) error {
	if name == "" || name == "." || name == ".." || len(name) > 1024 || !utf8.ValidString(name) || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("附件名称必须是安全的非空文件名（不能包含路径）")
	}
	for _, c := range name {
		if unicode.IsControl(c) {
			return fmt.Errorf("附件名称不能包含控制字符")
		}
	}
	return nil
}

func formFileContentType(value string) (string, error) {
	if value == "" {
		return "application/octet-stream", nil
	}
	if len(value) > 1024 {
		return "", fmt.Errorf("附件 MIME 类型过长")
	}
	for _, c := range value {
		if unicode.IsControl(c) {
			return "", fmt.Errorf("附件 MIME 类型不合法")
		}
	}
	kind, params, err := mime.ParseMediaType(value)
	if err != nil || !strings.Contains(kind, "/") || strings.Contains(kind, "*") {
		return "", fmt.Errorf("附件 MIME 类型不合法")
	}
	for _, v := range params {
		if !utf8.ValidString(v) {
			return "", fmt.Errorf("附件 MIME 参数不合法")
		}
		for _, c := range v {
			if unicode.IsControl(c) {
				return "", fmt.Errorf("附件 MIME 参数不合法")
			}
		}
	}
	normalized := mime.FormatMediaType(kind, params)
	if normalized == "" || len(normalized) > 1024 {
		return "", fmt.Errorf("附件 MIME 类型不合法")
	}
	return normalized, nil
}

// ImportFormFile is the renderer binding for bytes chosen with <input type=file>.
// It stores a private COPY, not a source path. References can be shared by
// requests/scenarios/projects; removing a row never deletes its attachment.
// Staging/quota decisions are serialized. Quota is rescanned from disk, so it
// survives restart and counts orphaned data rather than relying on a cache.
func (s *Service) ImportFormFile(name, contentType, dataBase64 string) (FormFile, error) {
	if err := validateFormFileName(name); err != nil {
		return FormFile{}, err
	}
	ct, err := formFileContentType(contentType)
	if err != nil {
		return FormFile{}, err
	}
	if len(dataBase64) > base64.StdEncoding.EncodedLen(maxFormFileBytes) {
		return FormFile{}, fmt.Errorf("单个附件超过 16 MiB 限制")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(dataBase64)
	if err != nil {
		return FormFile{}, fmt.Errorf("附件 Base64 数据不合法")
	}
	if len(data) > maxFormFileBytes {
		return FormFile{}, fmt.Errorf("单个附件超过 16 MiB 限制")
	}
	return s.storeFormFile(name, ct, data)
}

// ImportFormFileFromPath stores a private copy of a file the user chose in a
// native dialog. A project only ever references the copy's opaque ID, never
// the source path, so moving or deleting the original does not break it.
func (s *Service) ImportFormFileFromPath(path string) (FormFile, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return FormFile{}, fmt.Errorf("无法读取所选文件")
	}
	if !info.Mode().IsRegular() {
		return FormFile{}, fmt.Errorf("只能选择普通文件")
	}
	if info.Size() > maxFormFileBytes {
		return FormFile{}, fmt.Errorf("单个附件超过 16 MiB 限制")
	}
	name := filepath.Base(path)
	if err := validateFormFileName(name); err != nil {
		return FormFile{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FormFile{}, fmt.Errorf("无法读取所选文件")
	}
	if len(data) > maxFormFileBytes {
		return FormFile{}, fmt.Errorf("单个附件超过 16 MiB 限制")
	}
	ct, err := formFileContentType(mime.TypeByExtension(strings.ToLower(filepath.Ext(name))))
	if err != nil {
		return FormFile{}, err
	}
	if ct == "application/octet-stream" {
		if sniffed, err := formFileContentType(http.DetectContentType(data)); err == nil {
			ct = sniffed
		}
	}
	return s.storeFormFile(name, ct, data)
}

// storeFormFile stages the bytes both entries save. Quota is rescanned from
// disk under uploadMu, so concurrent imports and sends cannot overrun it.
func (s *Service) storeFormFile(name, ct string, data []byte) (FormFile, error) {
	s.uploadMu.Lock()
	defer s.uploadMu.Unlock()
	root, err := s.openFormUploads(true)
	if err != nil {
		return FormFile{}, err
	}
	defer root.Close()
	used, err := formUploadUsage(root)
	if err != nil {
		return FormFile{}, err
	}
	if used+int64(len(data)) > maxFormUploadStorageBytes {
		return FormFile{}, fmt.Errorf("附件存储超过工作区 128 MiB 限额")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return FormFile{}, fmt.Errorf("无法生成附件 ID")
	}
	meta := FormFile{ID: "file-" + hex.EncodeToString(random[:]), Name: name, Size: int64(len(data)), ContentType: ct}
	// Mkdir is exclusive. Never clean up an existing ID on a collision/failure.
	if err := root.Mkdir(meta.ID, 0o700); err != nil {
		return FormFile{}, fmt.Errorf("无法创建附件目录")
	}
	dir, err := openFormUploadDir(root, meta.ID)
	if err != nil {
		_ = root.Remove(meta.ID)
		return FormFile{}, err
	}
	defer dir.Close()
	committed := false
	dataCreated, metaCreated := false, false
	defer func() {
		if !committed {
			// Only our two newly created managed files; never RemoveAll a path.
			if metaCreated {
				_ = dir.Remove("meta.json")
			}
			if dataCreated {
				_ = dir.Remove("content.bin")
			}
			_ = root.Remove(meta.ID)
		}
	}()
	dataCreated, err = writeFormUploadFile(dir, "content.bin", data)
	if err != nil {
		return FormFile{}, err
	}
	metadata, err := json.Marshal(meta)
	if err != nil {
		return FormFile{}, fmt.Errorf("无法编码附件信息")
	}
	metaCreated, err = writeFormUploadFile(dir, "meta.json", metadata)
	if err != nil {
		return FormFile{}, err
	}
	committed = true
	return meta, nil
}

// created tells the caller exactly which managed files it owns for rollback.
func writeFormUploadFile(root *os.Root, name string, data []byte) (created bool, err error) {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false, fmt.Errorf("无法创建附件文件")
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return true, fmt.Errorf("无法写入附件文件")
	}
	if err := f.Sync(); err != nil {
		return true, fmt.Errorf("无法持久化附件文件")
	}
	if err := f.Close(); err != nil {
		return true, fmt.Errorf("无法关闭附件文件")
	}
	return true, nil
}

// All operations below are rooted in an open directory handle. Lstat rejects
// symlinks (even inward ones), SameFile checks the opened object, and os.Root
// prevents a raced directory replacement from escaping the managed subtree.
func (s *Service) openFormUploads(create bool) (*os.Root, error) {
	if s.store == nil || s.store.Path() == "" {
		return nil, fmt.Errorf("附件存储不可用")
	}
	if create {
		if err := s.store.ensureRoot(); err != nil {
			return nil, fmt.Errorf("附件工作区不可用")
		}
	}
	path := filepath.Dir(s.store.Path())
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("附件工作区不是安全目录")
	}
	workspace, err := os.OpenRoot(path)
	if err != nil {
		return nil, fmt.Errorf("无法打开附件工作区")
	}
	defer workspace.Close()
	opened, err := workspace.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("附件工作区已改变")
	}
	if create {
		if err := workspace.Mkdir("uploads", 0o700); err != nil && !os.IsExist(err) {
			return nil, fmt.Errorf("无法创建附件存储")
		}
	}
	root, err := openFormUploadDir(workspace, "uploads")
	if err != nil {
		return nil, err
	}
	if create {
		f, err := root.Open(".")
		if err != nil {
			root.Close()
			return nil, fmt.Errorf("无法设置附件权限")
		}
		info, statErr := f.Stat()
		if statErr == nil {
			err = f.Chmod(info.Mode().Perm() & 0o700)
		} else {
			err = statErr
		}
		f.Close()
		if err != nil {
			root.Close()
			return nil, fmt.Errorf("无法设置附件权限")
		}
	}
	return root, nil
}

func openFormUploadDir(parent *os.Root, name string) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("附件目录缺失、损坏或包含符号链接")
	}
	root, err := parent.OpenRoot(name)
	if err != nil {
		return nil, fmt.Errorf("无法打开附件目录")
	}
	opened, err := root.Stat(".")
	current, currentErr := parent.Lstat(name)
	if err != nil || currentErr != nil || current.Mode()&os.ModeSymlink != 0 || !os.SameFile(info, opened) || !os.SameFile(info, current) {
		root.Close()
		return nil, fmt.Errorf("附件目录已改变")
	}
	return root, nil
}

func formUploadUsage(root *os.Root) (int64, error) {
	var total int64
	err := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("无法检查附件存储限额")
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("无法检查附件存储限额")
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return fmt.Errorf("附件存储包含符号链接或非普通文件")
		}
		if info.Mode().IsRegular() {
			// The only non-data files are bounded metadata at uploads/<id>/meta.json.
			parts := strings.Split(path, "/")
			if len(parts) == 2 && formFileID.MatchString(parts[0]) && parts[1] == "meta.json" && info.Size() <= maxFormFileMetadataBytes {
				return nil
			}
			total += info.Size()
			if total > maxFormUploadStorageBytes {
				return fmt.Errorf("附件存储超过工作区 128 MiB 限额")
			}
		}
		return nil
	})
	return total, err
}

func (s *Service) resolveFormFile(ctx context.Context, id string) (FormFile, []byte, error) {
	if err := ctx.Err(); err != nil {
		return FormFile{}, nil, err
	}
	if !formFileID.MatchString(id) {
		return FormFile{}, nil, fmt.Errorf("附件 ID 不合法，请重新选择文件")
	}
	// Committed attachments are immutable and ImportFormFile publishes the ID
	// only after both files are durable. Reads must not wait behind staging/fsync;
	// a guessed in-progress ID is rejected by the same metadata/size checks.

	root, err := s.openFormUploads(false)
	if err != nil {
		return FormFile{}, nil, err
	}
	defer root.Close()
	dir, err := openFormUploadDir(root, id)
	if err != nil {
		return FormFile{}, nil, err
	}
	defer dir.Close()
	metadata, err := readFormUploadFile(ctx, dir, "meta.json", maxFormFileMetadataBytes)
	if err != nil {
		return FormFile{}, nil, err
	}
	meta, err := decodeFormFileMetadata(metadata)
	if err != nil {
		return FormFile{}, nil, err
	}
	ct, ctErr := formFileContentType(meta.ContentType)
	if meta.ID != id || meta.Size < 0 || meta.Size > maxFormFileBytes || validateFormFileName(meta.Name) != nil || ctErr != nil || ct != meta.ContentType {
		return FormFile{}, nil, fmt.Errorf("附件信息损坏或大小超过 16 MiB")
	}
	data, err := readFormUploadFile(ctx, dir, "content.bin", maxFormFileBytes)
	if err != nil {
		return FormFile{}, nil, err
	}
	if int64(len(data)) != meta.Size {
		return FormFile{}, nil, fmt.Errorf("附件大小与持久化信息不一致")
	}
	return meta, data, nil
}

func readFormUploadFile(ctx context.Context, root *os.Root, name string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("附件文件缺失、非普通文件或超过大小限制")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("无法打开附件文件")
	}
	defer f.Close()
	opened, err := f.Stat()
	current, currentErr := root.Lstat(name)
	if err != nil || currentErr != nil || !current.Mode().IsRegular() || !os.SameFile(info, opened) || !os.SameFile(info, current) {
		return nil, fmt.Errorf("附件文件已改变")
	}
	var buf bytes.Buffer
	buf.Grow(int(info.Size()))
	_, err = io.Copy(&buf, io.LimitReader(formContextReader{ctx, f}, limit+1))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("读取附件文件失败")
	}
	if int64(buf.Len()) != info.Size() || int64(buf.Len()) > limit {
		return nil, fmt.Errorf("附件文件大小已改变")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type formContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r formContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > 32<<10 {
		p = p[:32<<10]
	}
	return r.reader.Read(p)
}

func decodeFormFileMetadata(data []byte) (FormFile, error) {
	bad := func() (FormFile, error) { return FormFile{}, fmt.Errorf("附件信息损坏") }
	d := json.NewDecoder(bytes.NewReader(data))
	opening, err := d.Token()
	if err != nil || opening != json.Delim('{') {
		return bad()
	}
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return bad()
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return bad()
		}
		switch key {
		case "id", "name", "size", "contentType":
		default:
			return bad()
		}
		seen[key] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return bad()
		}
	}
	closing, err := d.Token()
	if err != nil || closing != json.Delim('}') || len(seen) != 4 {
		return bad()
	}
	if _, err := d.Token(); err != io.EOF {
		return bad()
	}
	var meta FormFile
	if err := json.Unmarshal(data, &meta); err != nil {
		return bad()
	}
	return meta, nil
}
