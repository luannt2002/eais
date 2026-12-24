package sheetops

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	googleSheetIDRe     = regexp.MustCompile(`^/spreadsheets/d/([a-zA-Z0-9_-]+)`)
	googleDriveFileIDRe = regexp.MustCompile(`^/file/d/([a-zA-Z0-9_-]+)`)
)

func NormalizeSpreadsheetHTTPSURL(rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("sheetops: URL không hợp lệ")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("sheetops: chỉ hỗ trợ đường dẫn HTTPS")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", fmt.Errorf("sheetops: không cho phép truy cập máy chủ nội bộ")
	}
	if ip := net.ParseIP(host); ip != nil && isBlockedIP(ip) {
		return "", fmt.Errorf("sheetops: không cho phép truy cập địa chỉ IP nội bộ")
	}
	if host == "docs.google.com" {
		if m := googleSheetIDRe.FindStringSubmatch(u.Path); len(m) == 2 {
			return fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=xlsx", m[1]), nil
		}
	}
	if host == "drive.google.com" {
		if m := googleDriveFileIDRe.FindStringSubmatch(u.Path); len(m) == 2 {
			return fmt.Sprintf("https://drive.google.com/uc?export=download&id=%s", m[1]), nil
		}
	}
	return u.String(), nil
}

func FetchWorkbookFromHTTPS(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	targetURL, err := NormalizeSpreadsheetHTTPSURL(rawURL)
	if err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		maxBytes = 25 << 20
	}
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	transport := &http.Transport{
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			host, _, splitErr := net.SplitHostPort(addr)
			if splitErr != nil {
				return nil, splitErr
			}
			ips, lerr := net.DefaultResolver.LookupIPAddr(dctx, host)
			if lerr != nil {
				return nil, lerr
			}
			for _, ipAddr := range ips {
				if isBlockedIP(ipAddr.IP) {
					return nil, fmt.Errorf("sheetops: chặn kết nối tới địa chỉ IP nội bộ")
				}
			}
			return dialer.DialContext(dctx, network, addr)
		},
	}
	client := &http.Client{
		Timeout:   35 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("sheetops: quá nhiều chuyển hướng HTTPS")
			}
			if !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("sheetops: chặn chuyển hướng sang HTTP không bảo mật")
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("sheetops: không tạo được yêu cầu tải tệp: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sheetops: không tải được tệp từ link HTTPS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sheetops: máy chủ trả về HTTP %d (hãy kiểm tra quyền chia sẻ của link)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("sheetops: lỗi đọc dữ liệu từ link HTTPS: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("sheetops: tệp từ link HTTPS vượt quá giới hạn dung lượng cho phép")
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return nil, fmt.Errorf("sheetops: link không trả về tệp .xlsx hợp lệ (nếu là Google Sheets, hãy bật 'Bất kỳ ai có đường liên kết đều có thể xem' hoặc tải file .xlsx về máy)")
	}
	return data, nil
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}
