-- Billas Go v1.1 X86 Edition Terpadu — DDL 23 tabel (§11.2 dokumen rencana)
-- Kontrak skema: additive setelah v1.1, tidak ada DROP kolom, tidak ada ubah makna kolom lama.

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_by INTEGER REFERENCES users(id),
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin')),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_login_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS routers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  host TEXT NOT NULL,
  api_port INTEGER NOT NULL DEFAULT 8728 CHECK (api_port BETWEEN 1 AND 65535),
  api_username TEXT NOT NULL,
  api_password_encrypted TEXT NOT NULL,
  use_tls INTEGER NOT NULL DEFAULT 0 CHECK (use_tls IN (0,1)),
  tls_insecure INTEGER NOT NULL DEFAULT 0 CHECK (tls_insecure IN (0,1)),
  tls_pin_sha256 TEXT,
  is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_routers_one_default
  ON routers(is_default) WHERE is_default = 1;
CREATE TABLE IF NOT EXISTS packages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  service_type TEXT NOT NULL CHECK (service_type IN ('hotspot','pppoe')),
  price_idr INTEGER NOT NULL CHECK (price_idr > 0),
  duration_days INTEGER CHECK (duration_days IS NULL OR duration_days > 0),
  billing_period_months INTEGER CHECK (billing_period_months IS NULL OR billing_period_months > 0),
  profile_name TEXT NOT NULL DEFAULT '',
  rate_limit TEXT NOT NULL DEFAULT '',
  available_on_captive INTEGER NOT NULL DEFAULT 0 CHECK (available_on_captive IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (
    (service_type = 'hotspot' AND duration_days IS NOT NULL) OR
    (service_type = 'pppoe' AND billing_period_months IS NOT NULL)
  )
);
CREATE TABLE IF NOT EXISTS customers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_code TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  phone TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  pppoe_username TEXT UNIQUE,
  pppoe_password_encrypted TEXT,
  portal_password_hash TEXT,
  package_id INTEGER REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','isolated','stopped')),
  billing_anchor_day INTEGER CHECK (billing_anchor_day BETWEEN 1 AND 31),
  paid_until TEXT,
  service_guaranteed_until TEXT,
  balance_idr INTEGER NOT NULL DEFAULT 0 CHECK (balance_idr >= 0),
  notes TEXT NOT NULL DEFAULT '',
  stopped_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_customers_status_paid_until
  ON customers(status, paid_until);
CREATE TABLE IF NOT EXISTS invoices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  invoice_number TEXT NOT NULL UNIQUE,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  package_id INTEGER REFERENCES packages(id),
  period_start TEXT NOT NULL,
  period_end TEXT NOT NULL,
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  paid_amount INTEGER NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
  status TEXT NOT NULL DEFAULT 'unpaid'
    CHECK (status IN ('unpaid','paid','expired','cancelled')),
  qr_string TEXT,
  due_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_invoices_customer_status
  ON invoices(customer_id, status, period_start);
CREATE TABLE IF NOT EXISTS orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  public_token TEXT NOT NULL UNIQUE,
  source TEXT NOT NULL DEFAULT 'hotspot'
    CHECK (source IN ('hotspot','captive_portal','pppoe')),
  package_id INTEGER REFERENCES packages(id),
  customer_id INTEGER REFERENCES customers(id),
  invoice_id INTEGER REFERENCES invoices(id),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','expired','cancelled','failed')),
  expires_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS vouchers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  order_id INTEGER NOT NULL UNIQUE REFERENCES orders(id),
  username TEXT NOT NULL UNIQUE,
  password_encrypted TEXT NOT NULL,
  profile_name TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'hotspot'
    CHECK (source IN ('hotspot','captive_portal','manual')),
  expires_at TEXT NOT NULL,
  revoked_at TEXT,
  password_shown_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS customer_payment_accounts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  provider TEXT NOT NULL,
  account_ref TEXT NOT NULL DEFAULT '',
  qris_unique_ref TEXT,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (customer_id, provider)
);
CREATE TABLE IF NOT EXISTS payment_transactions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  merchant_ref TEXT NOT NULL UNIQUE,
  provider_ref TEXT NOT NULL DEFAULT '',
  order_id INTEGER REFERENCES orders(id),
  invoice_id INTEGER REFERENCES invoices(id),
  customer_id INTEGER REFERENCES customers(id),
  amount INTEGER NOT NULL CHECK (amount > 0),
  paid_amount INTEGER,
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','expired','failed','mismatch','unmatched')),
  payment_url TEXT,
  qr_string TEXT,
  expires_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS webhook_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  event_key TEXT NOT NULL,
  merchant_ref TEXT NOT NULL DEFAULT '',
  amount INTEGER,
  status TEXT NOT NULL DEFAULT 'received'
    CHECK (status IN ('received','processed','duplicate','mismatch','unmatched','simulated')),
  raw_body_hash TEXT NOT NULL,
  processed_at TEXT,
  created_at TEXT NOT NULL,
  UNIQUE (provider, event_key)
);
CREATE TABLE IF NOT EXISTS captive_portal_sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER REFERENCES routers(id),
  ssid TEXT NOT NULL,
  client_ip TEXT NOT NULL DEFAULT '',
  client_mac TEXT NOT NULL DEFAULT '',
  session_token_hash TEXT NOT NULL UNIQUE,
  order_id INTEGER REFERENCES orders(id),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','ordered','paid','expired')),
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS customer_qris_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  fixed_code INTEGER NOT NULL CHECK (fixed_code BETWEEN 1 AND 999),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'active'
    CHECK (status IN ('active','quarantine','released')),
  quarantine_until TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_qris_codes_active_payable
  ON customer_qris_codes(payable_amount) WHERE status = 'active';
CREATE TABLE IF NOT EXISTS manual_qris_payments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER REFERENCES customers(id),
  invoice_id INTEGER REFERENCES invoices(id),
  amount INTEGER NOT NULL CHECK (amount > 0),
  paid_at TEXT,
  reference TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'claim'
    CHECK (status IN ('claim','confirmed','rejected','unmatched')),
  confirmed_by INTEGER REFERENCES users(id),
  confirmed_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS simulator_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('sign','bypass')),
  target_ref TEXT NOT NULL DEFAULT '',
  signature_masked TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS api_tester_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  method TEXT NOT NULL,
  path TEXT NOT NULL,
  status_code INTEGER,
  request_masked TEXT NOT NULL DEFAULT '',
  response_masked TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS burst_presets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  package_id INTEGER REFERENCES packages(id),
  name TEXT NOT NULL,
  name_key TEXT NOT NULL,
  input_json TEXT NOT NULL,
  rate_limit TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (admin_user_id, name_key)
);
CREATE TABLE IF NOT EXISTS burst_journal (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  router_id INTEGER REFERENCES routers(id),
  kind TEXT NOT NULL CHECK (kind IN ('calc','apply','restore')),
  target_kind TEXT CHECK (target_kind IN ('ppp_profile','hotspot_profile','simple_queue')),
  target_name TEXT NOT NULL DEFAULT '',
  target_id TEXT NOT NULL DEFAULT '',
  input_json TEXT NOT NULL DEFAULT '{}',
  old_value TEXT NOT NULL DEFAULT '',
  new_value TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'ok'
    CHECK (status IN ('ok','failed','conflict')),
  client_request_id TEXT,
  message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_burst_journal_client_request
  ON burst_journal(client_request_id) WHERE client_request_id IS NOT NULL;
CREATE TABLE IF NOT EXISTS retry_queue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_type TEXT NOT NULL,
  router_id INTEGER REFERENCES routers(id),
  payload_json TEXT NOT NULL DEFAULT '{}',
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','running','done','dead')),
  attempts INTEGER NOT NULL DEFAULT 0,
  next_run_at TEXT NOT NULL,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_retry_due ON retry_queue(status, next_run_at);
CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_hash TEXT NOT NULL UNIQUE,
  user_type TEXT NOT NULL CHECK (user_type IN ('admin','customer')),
  user_id INTEGER NOT NULL,
  csrf_hash TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS rate_limits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  bucket_key TEXT NOT NULL,
  window_start TEXT NOT NULL,
  count INTEGER NOT NULL DEFAULT 0,
  UNIQUE (bucket_key, window_start)
);
CREATE TABLE IF NOT EXISTS job_state (
  task_name TEXT PRIMARY KEY,
  last_started_at TEXT,
  last_finished_at TEXT,
  last_status TEXT NOT NULL DEFAULT 'never',
  next_run_at TEXT
);
CREATE TABLE IF NOT EXISTS audit_trail (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  actor_type TEXT NOT NULL CHECK (actor_type IN ('admin','customer','system','provider')),
  actor_id INTEGER,
  action TEXT NOT NULL,
  entity TEXT NOT NULL DEFAULT '',
  entity_id TEXT NOT NULL DEFAULT '',
  detail_json TEXT NOT NULL DEFAULT '{}',
  ip_address TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_action_created
  ON audit_trail(action, created_at);
