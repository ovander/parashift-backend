-- DB-1: composite indexes on hot-path, tenant-scoped query columns to avoid
-- full scans at scale. shortcut: built in-transaction (brief write lock); for a
-- very large audit_logs, rebuild CONCURRENTLY out-of-band instead.
CREATE INDEX IF NOT EXISTS idx_shift_assignments_tenant_date
  ON shift_assignments (tenant_id, shift_date);

CREATE INDEX IF NOT EXISTS idx_audit_logs_tenant_created
  ON audit_logs (tenant_id, created_at);

-- Partial: the expiry query only ever looks at rows that have an expiry date.
CREATE INDEX IF NOT EXISTS idx_employee_qualifications_tenant_expiry
  ON employee_qualifications (tenant_id, expiry_date)
  WHERE expiry_date IS NOT NULL;
