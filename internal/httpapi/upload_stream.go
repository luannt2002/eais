package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultMaxConcurrentUploads = 4
	streamCopyBufBytes          = 32 << 10
	maxFormFieldBytes           = 4 << 10
)

var (
	errUploadTooLarge     = errors.New("tệp tải lên vượt quá giới hạn 20MB")
	errUploadMissingFile  = errors.New("thiếu trường file trong yêu cầu tải lên")
	errUploadNotMultipart = errors.New("yêu cầu phải là multipart/form-data chứa trường file (tối đa 20MB)")
	globalUploadSemaphore = make(chan struct{}, defaultMaxConcurrentUploads)
)

func tryAcquireUploadSlot() (func(), bool) {
	select {
	case globalUploadSemaphore <- struct{}{}:
		var released bool
		return func() {
			if !released {
				released = true
				<-globalUploadSemaphore
			}
		}, true
	default:
		return nil, false
	}
}

type streamedUpload struct {
	Filename  string
	Title     string
	TempPath  string
	Size      int64
	ValidFrom string
	ValidTo   string
	cleanup   func()
}

func (u *streamedUpload) Cleanup() {
	if u != nil && u.cleanup != nil {
		u.cleanup()
		u.cleanup = nil
	}
}

func streamMultipartUpload(w http.ResponseWriter, r *http.Request, maxBytes int64) (*streamedUpload, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+64*1024)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, errUploadNotMultipart
	}

	out := &streamedUpload{}
	var tmpPath string
	cleanTmp := func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
			tmpPath = ""
		}
	}
	buf := make([]byte, streamCopyBufBytes)

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanTmp()
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				return nil, errUploadTooLarge
			}
			return nil, errUploadNotMultipart
		}

		name := part.FormName()
		switch name {
		case "file":
			if tmpPath != "" {
				_ = part.Close()
				continue
			}
			tmp, cerr := os.CreateTemp("", "eais-upload-*")
			if cerr != nil {
				_ = part.Close()
				cleanTmp()
				return nil, cerr
			}
			tmpPath = tmp.Name()
			n, copyErr := io.CopyBuffer(tmp, io.LimitReader(part, maxBytes+1), buf)
			closeErr := tmp.Close()
			_ = part.Close()
			if copyErr != nil {
				cleanTmp()
				var maxErr *http.MaxBytesError
				if errors.As(copyErr, &maxErr) {
					return nil, errUploadTooLarge
				}
				return nil, errUploadNotMultipart
			}
			if closeErr != nil {
				cleanTmp()
				return nil, closeErr
			}
			if n > maxBytes {
				cleanTmp()
				return nil, errUploadTooLarge
			}
			out.Filename = part.FileName()
			out.TempPath = tmpPath
			out.Size = n
		case "title":
			raw, _ := io.ReadAll(io.LimitReader(part, maxFormFieldBytes))
			_ = part.Close()
			out.Title = strings.TrimSpace(string(raw))
		case "valid_from":
			raw, _ := io.ReadAll(io.LimitReader(part, maxFormFieldBytes))
			_ = part.Close()
			out.ValidFrom = strings.TrimSpace(string(raw))
		case "valid_to":
			raw, _ := io.ReadAll(io.LimitReader(part, maxFormFieldBytes))
			_ = part.Close()
			out.ValidTo = strings.TrimSpace(string(raw))
		default:
			_, _ = io.CopyBuffer(io.Discard, io.LimitReader(part, maxFormFieldBytes), buf)
			_ = part.Close()
		}
	}

	if tmpPath == "" {
		return nil, errUploadMissingFile
	}
	out.cleanup = cleanTmp
	return out, nil
}

func applyUploadedTitle(md, filename, title string) string {
	cleanTitle := strings.Join(strings.Fields(title), " ")
	if cleanTitle == "" {
		return md
	}
	trimmed := strings.TrimLeft(md, "\r\n ")
	if strings.HasPrefix(trimmed, "# ") {
		if nl := strings.IndexByte(trimmed, '\n'); nl > 0 {
			first := strings.TrimSpace(strings.TrimPrefix(trimmed[:nl], "# "))
			stem := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
			if strings.EqualFold(first, stem) || strings.EqualFold(first, filepath.Base(filename)) || strings.EqualFold(first, "Sheet") {
				return "# " + cleanTitle + trimmed[nl:]
			}
		}
		return md
	}
	return "# " + cleanTitle + "\n\n" + md
}
