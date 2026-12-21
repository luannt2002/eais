package pgtx

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/pkg/safenet"
)

var ValidDSNEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func IsForbiddenPlatformEnv(name string) bool {
	up := strings.ToUpper(strings.TrimSpace(name))
	if up == "EAIS_PG_DSN" || up == "EAIS_PG_ADMIN_DSN" || up == "EAIS_SSO_SIGNING_KEY" || up == "EAIS_MASTER_KEY" || up == "EAIS_KEYVAULT_KEYS" {
		return true
	}
	return strings.HasPrefix(up, "EAIS_BYOK_KEK") || strings.HasPrefix(up, "DATABASE_URL")
}

func CheckDSNHostPolicy(ctx context.Context, host, label string) error {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("EAIS_BLOCK_PRIVATE_DB_DSN")), "true") {
		return nil
	}
	h := strings.TrimSpace(host)
	if h == "" || strings.EqualFold(h, "localhost") {
		return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: host DB nội bộ bị chặn bởi EAIS_BLOCK_PRIVATE_DB_DSN", label))
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		if safenet.IsPrivateAddr(addr.Unmap()) {
			return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: địa chỉ DB nội bộ bị chặn bởi EAIS_BLOCK_PRIVATE_DB_DSN", label))
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", h)
	if err != nil {
		return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: không phân giải được host DB", label))
	}
	for _, ip := range ips {
		if safenet.IsPrivateAddr(ip.Unmap()) {
			return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: host DB phân giải ra IP nội bộ bị chặn", label))
		}
	}
	return nil
}

func ConnectSafeReadOnly(ctx context.Context, envName string) (*pgx.Conn, error) {
	return ConnectSafeFromEnv(ctx, envName, true)
}

func ConnectSafeFromEnv(ctx context.Context, envName string, readOnly bool) (*pgx.Conn, error) {
	name := strings.TrimSpace(envName)
	if !ValidDSNEnvName.MatchString(name) {
		return nil, contracts.Errorf(contracts.FaultInput, "dsn_env phải là tên biến môi trường hợp lệ (chỉ gồm chữ, số, dấu gạch dưới)")
	}
	if IsForbiddenPlatformEnv(name) {
		return nil, contracts.Errorf(contracts.FaultPolicy, "dsn_env không được phép trỏ vào biến nội bộ của nền tảng")
	}
	dsn := strings.TrimSpace(os.Getenv(name))
	if dsn == "" {
		return nil, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("biến môi trường %s trống hoặc chưa được cấu hình", name))
	}
	return ConnectSafeDSN(ctx, dsn, "biến "+name, readOnly)
}

func ConnectSafeDSN(ctx context.Context, dsn, label string, readOnly bool) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(strings.TrimSpace(dsn))
	if err != nil {
		return nil, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("%s: chuỗi kết nối không đọc được (chi tiết bị che)", label))
	}
	if err := CheckDSNHostPolicy(ctx, cfg.Host, label); err != nil {
		return nil, err
	}
	if readOnly {
		cfg.DefaultQueryExecMode = pgx.QueryExecModeDescribeExec
	}
	cfg.RuntimeParams["statement_timeout"] = "10000"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), fmt.Errorf("không kết nối được database (%s): %s", label, PGCode(err)))
	}
	var super, bypass bool
	if err := conn.QueryRow(ctx, "SELECT rolsuper, rolbypassrls FROM pg_catalog.pg_roles WHERE rolname = current_user").Scan(&super, &bypass); err != nil {
		_ = conn.Close(ctx)
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if super || bypass {
		_ = conn.Close(ctx)
		return nil, contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: vai superuser / BYPASSRLS bị từ chối", label))
	}
	return conn, nil
}
