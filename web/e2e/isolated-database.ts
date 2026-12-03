const ISOLATED_DATABASE_NAME = /^guliangiam_(e2e|test|console_verify)_[a-z0-9_]+$/;
const LOCAL_HOSTS = new Set(["localhost", "127.0.0.1", "[::1]", "::1"]);

type Environment = Record<string, string | undefined>;

export type IsolatedE2EConfig = {
  dsn: string;
  databaseName: string;
  apiOrigin: string;
  apiPort: number;
};

function assertLocalTargets(targets: string[], variable: string): void {
  for (const target of targets) {
    if (!LOCAL_HOSTS.has(target) && !target.startsWith("/")) {
      throw new Error(`${variable} 只允许指向本地隔离 PostgreSQL`);
    }
  }
}

function parsePostgresDsn(value: string, variable: string): URL {
  let parsed: URL;
  try {
    parsed = new URL(value);
  } catch {
    throw new Error(`${variable} 必须是可解析的 PostgreSQL URL`);
  }
  if (parsed.protocol !== "postgres:" && parsed.protocol !== "postgresql:") {
    throw new Error(`${variable} 必须使用 PostgreSQL 协议`);
  }
  if (parsed.searchParams.has("dbname") || parsed.searchParams.has("database")) {
    throw new Error(`${variable} 的数据库名必须来自 URL 路径，禁止查询参数覆盖`);
  }
  const hostValues = parsed.searchParams.getAll("host");
  const addressValues = parsed.searchParams.getAll("hostaddr");
  if ([...hostValues, ...addressValues].some((item) => !item.trim())) {
    throw new Error(`${variable} 的主机参数不能包含空目标`);
  }
  const hostTargets = [
    ...(parsed.hostname ? [parsed.hostname] : []),
    ...hostValues.flatMap((item) =>
      item
        .split(",")
        .map((target) => target.trim())
        .filter(Boolean),
    ),
  ];
  const addressTargets = addressValues.flatMap((item) =>
    item
      .split(",")
      .map((target) => target.trim())
      .filter(Boolean),
  );
  if (hostTargets.length === 0) {
    throw new Error(`${variable} 必须显式指定本地主机，禁止继承 PGHOST`);
  }
  assertLocalTargets(hostTargets, variable);
  assertLocalTargets(addressTargets, variable);
  return parsed;
}

function databaseName(parsed: URL, variable: string): string {
  let name: string;
  try {
    name = decodeURIComponent(parsed.pathname.replace(/^\/+/, ""));
  } catch {
    throw new Error(`${variable} 的数据库名不是合法编码`);
  }
  if (!name) throw new Error(`${variable} 缺少数据库名`);
  return name;
}

export function resolveIsolatedE2EConfig(env: Environment = process.env): IsolatedE2EConfig | null {
  if (env.E2E_PREPARE_FE24_FIXTURES !== "true") return null;
  const dsn = env.DATABASE_URL?.trim();
  const expectedName = env.E2E_ISOLATED_DATABASE_NAME?.trim();
  if (!dsn || !expectedName) {
    throw new Error("夹具写入要求 DATABASE_URL 与 E2E_ISOLATED_DATABASE_NAME 同时指向隔离库");
  }

  const parsed = parsePostgresDsn(dsn, "DATABASE_URL");
  if (!parsed.searchParams.has("hostaddr") && env.PGHOSTADDR?.trim()) {
    assertLocalTargets(
      env.PGHOSTADDR.split(",")
        .map((target) => target.trim())
        .filter(Boolean),
      "PGHOSTADDR",
    );
  }
  const actualName = databaseName(parsed, "DATABASE_URL");
  if (actualName !== expectedName) {
    throw new Error("DATABASE_URL 与 E2E_ISOLATED_DATABASE_NAME 的数据库名不一致");
  }
  if (!ISOLATED_DATABASE_NAME.test(actualName)) {
    throw new Error("拒绝向非隔离命名约定的数据库写入 E2E 夹具");
  }
  for (const variable of ["DB_DSN", "POSTGRES_DSN", "APP_DATABASE_URL", "MIGRATION_DATABASE_URL"]) {
    const value = env[variable]?.trim();
    if (value && databaseName(parsePostgresDsn(value, variable), variable) !== expectedName) {
      throw new Error(`${variable} 未指向 E2E 隔离库`);
    }
  }

  const apiTarget = env.VITE_API_TARGET || "http://127.0.0.1:8001";
  let api: URL;
  try {
    api = new URL(apiTarget);
  } catch {
    throw new Error("VITE_API_TARGET 必须是可解析的 URL");
  }
  if (api.protocol !== "http:" || !LOCAL_HOSTS.has(api.hostname)) {
    throw new Error("VITE_API_TARGET 只允许指向本地 HTTP 后端");
  }
  if (api.pathname !== "/" || api.search || api.hash) {
    throw new Error("VITE_API_TARGET 必须是后端 origin，不能包含路径、查询或片段");
  }
  api.hostname = "127.0.0.1";
  return {
    dsn,
    databaseName: actualName,
    apiOrigin: api.origin,
    apiPort: Number(api.port || 80),
  };
}

export function assertIsolatedFixtureTarget(): void {
  resolveIsolatedE2EConfig();
}
