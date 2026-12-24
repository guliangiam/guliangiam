-- RLS 运行期抽查夹具（仅用于 guliangiam_rls_verify 隔离库）
-- 以 superuser(postgres) 执行。所有 ID 均为合成固定值。
\set ON_ERROR_STOP on

-- 两个租户登录角色继承应用角色的表级 GRANT（RLS 策略仍强制）
GRANT guliangiam_app TO rls_tenant_a;
GRANT guliangiam_app TO rls_tenant_b;

-- 两个租户组织
INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES
  ('019a0000-0000-7000-8000-000000000001','rls-org-a','RLS Org A'),
  ('019b0000-0000-7000-8000-000000000002','rls-org-b','RLS Org B')
ON CONFLICT (id) DO NOTHING;

-- 每租户一个用户（sessions.user_id 外键）
INSERT INTO guliangiam.users (id, organization_id, username) VALUES
  ('019a0000-0000-7000-8000-000000000101','019a0000-0000-7000-8000-000000000001','rls_usera'),
  ('019b0000-0000-7000-8000-000000000102','019b0000-0000-7000-8000-000000000002','rls_userb')
ON CONFLICT (id) DO NOTHING;

-- 每租户一个应用（sessions.application_id 外键）
INSERT INTO guliangiam.applications (id, organization_id, slug, display_name) VALUES
  ('019a0000-0000-7000-8000-000000000201','019a0000-0000-7000-8000-000000000001','rls-app-a','RLS App A'),
  ('019b0000-0000-7000-8000-000000000202','019b0000-0000-7000-8000-000000000002','rls-app-b','RLS App B')
ON CONFLICT (id) DO NOTHING;

-- 每租户一个通知渠道商（notifications.provider_id 外键）
INSERT INTO guliangiam.notification_providers (id, organization_id, name, access_token) VALUES
  ('019a0000-0000-7000-8000-000000000301','019a0000-0000-7000-8000-000000000001','rls-provider-a','synthetic-token-a'),
  ('019b0000-0000-7000-8000-000000000302','019b0000-0000-7000-8000-000000000002','rls-provider-b','synthetic-token-b')
ON CONFLICT (id) DO NOTHING;

-- 通知表：每租户一行
INSERT INTO guliangiam.notifications (id, organization_id, provider_id, recipient, content) VALUES
  ('019a0000-0000-7000-8000-000000000401','019a0000-0000-7000-8000-000000000001',
   '019a0000-0000-7000-8000-000000000301','a@rls.example','hello-a'),
  ('019b0000-0000-7000-8000-000000000402','019b0000-0000-7000-8000-000000000002',
   '019b0000-0000-7000-8000-000000000302','b@rls.example','hello-b')
ON CONFLICT (id) DO NOTHING;

-- 会话表：每租户一行
INSERT INTO guliangiam.sessions (id, user_id, application_id, expires_at) VALUES
  ('019a0000-0000-7000-8000-000000000501','019a0000-0000-7000-8000-000000000101',
   '019a0000-0000-7000-8000-000000000201', now() + interval '1 day'),
  ('019b0000-0000-7000-8000-000000000502','019b0000-0000-7000-8000-000000000102',
   '019b0000-0000-7000-8000-000000000202', now() + interval '1 day')
ON CONFLICT (id) DO NOTHING;

-- 审计链表 records：每租户一行
INSERT INTO guliangiam.records (id, organization_id, action, resource_type) VALUES
  ('019a0000-0000-7000-8000-000000000601','019a0000-0000-7000-8000-000000000001','rls.probe.a','rls_probe'),
  ('019b0000-0000-7000-8000-000000000602','019b0000-0000-7000-8000-000000000002','rls.probe.b','rls_probe')
ON CONFLICT (id) DO NOTHING;

ANALYZE guliangiam.notifications;
ANALYZE guliangiam.sessions;
ANALYZE guliangiam.records;
