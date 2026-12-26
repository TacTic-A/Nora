package user

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	adminapp "github.com/norapanel/nora/internal/app/admin"
	_ "modernc.org/sqlite"
)

func openCreatedTrafficTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "accounting.sqlite3")
	db, err := sql.Open("sqlite", "file:"+path+"?_busy_timeout=5000")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	schema := `
CREATE TABLE admins (
	id INTEGER PRIMARY KEY,
	username TEXT,
	role TEXT DEFAULT 'standard',
	users_usage INTEGER DEFAULT 0,
	created_traffic INTEGER DEFAULT 0,
	deleted_users_usage INTEGER DEFAULT 0,
	data_limit INTEGER NULL,
	traffic_limit_mode TEXT DEFAULT 'used_traffic',
	use_service_traffic_limits INTEGER DEFAULT 0,
	delete_user_usage_limit_enabled INTEGER DEFAULT 0,
	delete_user_usage_limit INTEGER NULL
);
CREATE TABLE services (id INTEGER PRIMARY KEY, name TEXT, is_disabled INTEGER DEFAULT 0);
CREATE TABLE hosts (id INTEGER PRIMARY KEY, inbound_tag TEXT, is_disabled INTEGER DEFAULT 0);
CREATE TABLE service_hosts (service_id INTEGER, host_id INTEGER);
CREATE TABLE service_admins (
	admin_id INTEGER,
	service_id INTEGER,
	traffic_limit_mode TEXT DEFAULT 'used_traffic',
	data_limit INTEGER NULL,
	created_traffic INTEGER DEFAULT 0,
	used_traffic INTEGER DEFAULT 0,
	users_limit INTEGER NULL,
	delete_user_usage_limit_enabled INTEGER DEFAULT 0,
	delete_user_usage_limit INTEGER NULL,
	deleted_users_usage INTEGER DEFAULT 0,
	updated_at DATETIME NULL
);
CREATE TABLE admin_created_traffic_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	admin_id INTEGER,
	service_id INTEGER NULL,
	amount INTEGER,
	action TEXT,
	created_at DATETIME
);
CREATE TABLE inbounds (tag TEXT PRIMARY KEY, protocol TEXT DEFAULT 'vless', is_disabled INTEGER DEFAULT 0);
CREATE TABLE nodes (id INTEGER PRIMARY KEY, status TEXT DEFAULT 'connected');
CREATE TABLE node_operations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	operation_type TEXT,
	node_id INTEGER NULL,
	user_id INTEGER NULL,
	payload TEXT,
	status TEXT,
	attempts INTEGER,
	idempotency_key TEXT UNIQUE,
	created_at DATETIME,
	updated_at DATETIME
);
CREATE TABLE xray_config (id INTEGER PRIMARY KEY, data TEXT);
CREATE TABLE users (
	id INTEGER PRIMARY KEY,
	username TEXT UNIQUE,
	runtime_username TEXT NULL,
	credential_key TEXT,
	subscription_token TEXT,
	flow TEXT,
	status TEXT,
	used_traffic INTEGER DEFAULT 0,
	data_limit INTEGER NULL,
	data_limit_reset_strategy TEXT DEFAULT 'no_reset',
	expire INTEGER NULL,
	admin_id INTEGER NULL,
	service_id INTEGER NULL,
	created_at DATETIME NULL,
	edit_at DATETIME NULL,
	online_at DATETIME NULL,
	on_hold_expire_duration INTEGER NULL,
	on_hold_timeout DATETIME NULL,
	auto_delete_in_days INTEGER NULL,
	last_status_change DATETIME NULL,
	note TEXT,
	telegram_id TEXT,
	contact_number TEXT,
	ip_limit INTEGER DEFAULT 0,
	speed_limit_kbps INTEGER DEFAULT 0,
	admin_disabled_at DATETIME NULL,
	service_limit_disabled_at DATETIME NULL,
	sub_revoked_at DATETIME NULL,
	subscription_revision INTEGER DEFAULT 0,
	username_claimed_at INTEGER DEFAULT 0
);
CREATE TABLE user_presence (user_id INTEGER PRIMARY KEY, online_at DATETIME NULL);
CREATE TABLE user_usage_logs (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER, used_traffic_at_reset INTEGER, reset_at DATETIME);
CREATE TABLE node_user_usages (user_id INTEGER, node_id INTEGER, used_traffic INTEGER);
CREATE TABLE next_plans (
	id INTEGER PRIMARY KEY,
	user_id INTEGER,
	position INTEGER,
	data_limit INTEGER,
	expire INTEGER NULL,
	add_remaining_traffic INTEGER DEFAULT 0,
	fire_on_either INTEGER DEFAULT 0,
	increase_data_limit INTEGER DEFAULT 0,
	start_on_first_connect INTEGER DEFAULT 0,
	trigger_on TEXT DEFAULT 'data'
);
CREATE TABLE user_credentials (id INTEGER PRIMARY KEY, user_id INTEGER, type TEXT, settings TEXT);
CREATE TABLE settings (id INTEGER PRIMARY KEY, user_speed_limit_enabled INTEGER DEFAULT 1);
INSERT INTO settings (id, user_speed_limit_enabled) VALUES (1, 1);
INSERT INTO nodes (id, status) VALUES (1, 'connected');
INSERT INTO services (id, name) VALUES (1, 'S1'), (2, 'S2');
INSERT INTO inbounds (tag, protocol) VALUES ('in1', 'vless');
INSERT INTO hosts (id, inbound_tag) VALUES (1, 'in1');
INSERT INTO service_hosts (service_id, host_id) VALUES (1, 1), (2, 1);
`
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	return db
}

func assertSQLInt64(t *testing.T, db *sql.DB, query string, want int64) {
	t.Helper()
	var got int64
	if err := db.QueryRow(query).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if got != want {
		t.Fatalf("%s: got %d, want %d", query, got, want)
	}
}

func assertSQLText(t *testing.T, db *sql.DB, query string, want string) {
	t.Helper()
	var got string
	if err := db.QueryRow(query).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if got != want {
		t.Fatalf("%s: got %q, want %q", query, got, want)
	}
}

func TestAutoNextPlanEnforcesAndChargesOwnerCreatedTraffic(t *testing.T) {
	ctx := context.Background()
	db := openCreatedTrafficTestDB(t)
	repo := NewRepository(db, "sqlite")
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	if _, err := db.ExecContext(ctx, `
INSERT INTO admins (id, username, role, created_traffic, data_limit, traffic_limit_mode, use_service_traffic_limits) VALUES
  (7, 'reseller_ok', 'standard', 500, 1000, 'created_traffic', 0),
  (8, 'reseller_full', 'standard', 900, 1000, 'created_traffic', 0),
  (9, 'reseller_missing_svc', 'standard', 0, NULL, 'created_traffic', 1);
INSERT INTO users (id, username, status, used_traffic, data_limit, admin_id, service_id, created_at) VALUES
  (1, 'u_ok', 'active', 200, 100, 7, 1, '2026-12-20 00:00:00'),
  (2, 'u_blocked', 'active', 200, 100, 8, 1, '2026-12-20 00:00:00'),
  (3, 'u_missing_svc', 'active', 200, 100, 9, 1, '2026-12-20 00:00:00');
INSERT INTO next_plans (id, user_id, position, data_limit, trigger_on) VALUES
  (11, 1, 0, 400, 'data'),
  (12, 2, 0, 400, 'data'),
  (13, 3, 0, 400, 'data');
`); err != nil {
		t.Fatal(err)
	}

	res, err := repo.reviewUserLifecycle(ctx, LifecycleOptions{Now: now, BatchSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if res.AppliedNextPlan != 1 || res.Limited != 2 {
		t.Fatalf("unexpected lifecycle result: %+v", res)
	}
	assertSQLText(t, db, `SELECT status FROM users WHERE id = 1`, "active")
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 7`, 900)
	assertSQLInt64(t, db, `SELECT COUNT(*) FROM admin_created_traffic_logs WHERE admin_id = 7 AND action = 'next_plan_activate' AND amount = 400`, 1)

	assertSQLText(t, db, `SELECT status FROM users WHERE id = 2`, "limited")
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 8`, 900)
	assertSQLInt64(t, db, `SELECT COUNT(*) FROM next_plans WHERE user_id = 2`, 1)

	assertSQLText(t, db, `SELECT status FROM users WHERE id = 3`, "limited")
	assertSQLInt64(t, db, `SELECT COUNT(*) FROM next_plans WHERE user_id = 3`, 1)
	assertSQLInt64(t, db, `SELECT COUNT(*) FROM admin_created_traffic_logs WHERE admin_id = 9`, 0)
}

func TestRecordCreatedTrafficFloorsAtZero(t *testing.T) {
	ctx := context.Background()
	db := openCreatedTrafficTestDB(t)
	repo := NewRepository(db, "sqlite")
	now := time.Now().UTC()

	if _, err := db.ExecContext(ctx, `INSERT INTO admins (id, username, role, created_traffic, data_limit, traffic_limit_mode) VALUES (7, 'reseller', 'standard', 100, 1000, 'created_traffic')`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	owner := adminapp.Admin{ID: 7, Role: adminapp.RoleStandard}
	if err := repo.recordCreatedTrafficTx(ctx, tx, owner, nil, -500, "user_limit_update", now); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 7`, 0)
}

func TestMutationsChargeAndCreditOwnerInsteadOfActor(t *testing.T) {
	ctx := context.Background()
	db := openCreatedTrafficTestDB(t)
	repo := NewRepository(db, "sqlite")

	if _, err := db.ExecContext(ctx, `
INSERT INTO admins (id, username, role, created_traffic, deleted_users_usage, data_limit, traffic_limit_mode, delete_user_usage_limit_enabled, delete_user_usage_limit) VALUES
  (1, 'root', 'full_access', 0, 0, NULL, 'used_traffic', 0, NULL),
  (7, 'reseller', 'standard', 500, 0, 1000, 'created_traffic', 1, 1000);
INSERT INTO users (id, username, status, used_traffic, data_limit, admin_id, service_id, created_at) VALUES
  (1, 'alice', 'active', 150, 500, 7, 1, '2026-12-20 00:00:00');
INSERT INTO next_plans (id, user_id, position, data_limit, trigger_on) VALUES
  (21, 1, 0, 300, 'data');
`); err != nil {
		t.Fatal(err)
	}
	actor := adminapp.Admin{ID: 1, Username: "root", Role: adminapp.RoleFullAccess}

	// Pure service transfer for non-service-scoped admin after reset must not inflate created_traffic.
	svc2 := int64(2)
	if _, err := repo.updateUserMutation(ctx, actor, UserTarget{ID: 1}, UserModify{ServiceID: &svc2}, map[string]json.RawMessage{"service_id": json.RawMessage("2")}); err != nil {
		t.Fatalf("service transfer failed: %v", err)
	}
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 7`, 500)

	// Raising limit by +200 charges owner (500 -> 700), not actor.
	limit700 := int64(700)
	mod700 := UserModify{}
	mod700.DataLimit = &limit700
	if _, err := repo.updateUserMutation(ctx, actor, UserTarget{ID: 1}, mod700, map[string]json.RawMessage{"data_limit": json.RawMessage("700")}); err != nil {
		t.Fatalf("limit increase failed: %v", err)
	}
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 7`, 700)
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 1`, 0)

	// Exceeding owner's 1000 cap is refused even for full_access actor.
	limit1200 := int64(1200)
	mod1200 := UserModify{}
	mod1200.DataLimit = &limit1200
	if _, err := repo.updateUserMutation(ctx, actor, UserTarget{ID: 1}, mod1200, map[string]json.RawMessage{"data_limit": json.RawMessage("1200")}); err == nil {
		t.Fatal("expected quota exceeded error when raising owner's user past owner limit")
	}

	// Manual next plan activation charges owner (700 -> 1000).
	if _, err := repo.activeNextMutation(ctx, actor, UserTarget{ID: 1}); err != nil {
		t.Fatalf("next plan activate failed: %v", err)
	}
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 7`, 1000)

	// Deleting owner's user with used_traffic=150 credits owner (1000 -> 850), not actor.
	if _, err := db.ExecContext(ctx, `UPDATE users SET used_traffic = 150 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.deleteUserMutation(ctx, actor, UserTarget{ID: 1}); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 7`, 850)
	assertSQLInt64(t, db, `SELECT deleted_users_usage FROM admins WHERE id = 7`, 150)
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 1`, 0)
	assertSQLInt64(t, db, `SELECT deleted_users_usage FROM admins WHERE id = 1`, 0)
}

func TestBulkCreatedTrafficSkipsFullAccessAndRejectsMissingServiceRow(t *testing.T) {
	ctx := context.Background()
	db := openCreatedTrafficTestDB(t)
	repo := NewRepository(db, "sqlite")
	now := time.Now().UTC()

	if _, err := db.ExecContext(ctx, `
INSERT INTO admins (id, username, role, created_traffic, data_limit, traffic_limit_mode, use_service_traffic_limits) VALUES
  (1, 'root', 'full_access', 0, NULL, 'created_traffic', 0),
  (9, 'svc_admin', 'standard', 0, NULL, 'created_traffic', 1);
`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	svc1 := int64(1)
	if err := repo.ensureBulkCreatedTrafficLimitsTx(ctx, tx, []createdTrafficIncrement{{adminID: 9, serviceID: &svc1, amount: 100}}); err == nil {
		t.Fatal("expected error for missing service_admins row")
	}
	if err := repo.recordBulkCreatedTrafficTx(ctx, tx, []createdTrafficIncrement{{adminID: 1, serviceID: &svc1, amount: 500}}, "bulk_limit_increase", now); err != nil {
		t.Fatal(err)
	}
	if err := repo.recordPeriodicResetCreatedTrafficTx(ctx, tx, resetCandidateRow{AdminID: ptrInt64(9), ServiceID: &svc1, AdminRole: "standard", UseServiceCap: true}, 250, now); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assertSQLInt64(t, db, `SELECT created_traffic FROM admins WHERE id = 1`, 0)
	assertSQLInt64(t, db, `SELECT COUNT(*) FROM admin_created_traffic_logs WHERE admin_id IN (1, 9)`, 0)
}

func ptrInt64(v int64) *int64 { return &v }
