#!/usr/bin/env python3
"""F1/F2 directed matrix: health probes vs business rate limiting under a Redis outage.

Architecture ruling under test:
  * `/healthz` `/livez` `/readyz` are exempt from business rate limiting
  * business paths fail close with 429 when the rate-limit Redis is unavailable
  * `RATE_LIMIT_REDIS_FAILURE_MODE=reject|local` selects fail-close vs local buckets
  * `/readyz` stays 200 but reports degraded while Redis is down
  * startup never crash-loops because Redis is unavailable
  * after recovery the shared `rate:*` keys are reused, not reset

Scenarios:
  probe-01  Redis up: probes 200, shared `rate:*` keys are created by auth traffic
  probe-02  Redis down (runtime): probes 200 + /readyz degraded, business 429
  probe-03  cold start while Redis is down: process listens, probes 200
  probe-04  same cold start: business姿态 recorded (fail-close vs local quota)
  probe-05  RATE_LIMIT_REDIS_FAILURE_MODE=local: business still limited, probes 200
  probe-06  Redis restored from RDB: pre-outage keys survive (last_time preserved)

The script owns the API process and Redis: it restarts both between scenarios but
never touches product code.

Usage:
  python3 tests/e2e/http/health_probe_matrix.py \
      --bin /tmp/e2e-bin/guliangiam --env-file /tmp/e2e.env \
      --redis-server /tmp/dl/redis-8.0.2/src/redis-server \
      --redis-cli /tmp/dl/redis-8.0.2/src/redis-cli \
      --out .trae/documents/2026-12-20-probe-matrix/probe-matrix.json
"""

from __future__ import annotations

import argparse
import json
import os
import signal
import socket
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path

BASE = os.environ.get("E2E_BASE_URL", "http://127.0.0.1:8001").rstrip("/")
PROBES = ["/healthz", "/livez", "/readyz"]
BUSINESS = "/api/v1/users?page=1&pageSize=1"
LOGIN = "/api/v1/auth/login"
REDIS_ENV = {
    "RATE_LIMIT_REDIS_ADDR": "127.0.0.1:6379",
    "RATE_LIMIT_REDIS_DB": "1",
    "RATE_LIMIT_REDIS_FAILURE_MODE": "reject",
}


COOKIES: dict[str, str] = {}


def http(path: str, timeout: float = 6.0, payload: dict | None = None):
    data = None
    headers = {"Accept": "application/json"}
    if payload is not None:
        data = json.dumps(payload).encode()
        headers["Content-Type"] = "application/json"
    if COOKIES:
        headers["Cookie"] = "; ".join(f"{key}={value}" for key, value in COOKIES.items())
    if payload is not None and COOKIES.get("csrf_token"):
        headers["X-CSRF-Token"] = COOKIES["csrf_token"]
    request = urllib.request.Request(f"{BASE}{path}", data=data, headers=headers, method="POST" if payload else "GET")
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            absorb(response.headers)
            return response.status, response.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as error:
        absorb(error.headers)
        return error.code, error.read().decode("utf-8", "replace")
    except Exception as error:  # connection refused / reset
        return 0, f"{type(error).__name__}: {error}"


def absorb(headers) -> None:
    for line in headers.get_all("Set-Cookie") or []:
        pair = line.split(";")[0]
        if "=" not in pair:
            continue
        name, value = pair.split("=", 1)
        if not value or "max-age=0" in line.lower():
            COOKIES.pop(name.strip(), None)
        else:
            COOKIES[name.strip()] = value.strip()


def port_open(host: str, port: int, timeout: float = 1.0) -> bool:
    with socket.socket() as sock:
        sock.settimeout(timeout)
        return sock.connect_ex((host, port)) == 0


def load_env(path: str) -> dict:
    env = {}
    for line in Path(path).read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        env[key.strip()] = value.strip()
    return env


class Stack:
    def __init__(self, args):
        self.args = args
        self.base_env = load_env(args.env_file)
        self.server: subprocess.Popen | None = None

    def start_server(self, overrides: dict, log_name: str) -> bool:
        env = dict(os.environ)
        env.update(self.base_env)
        env.update(overrides)
        log = open(f"/tmp/{log_name}.log", "w", encoding="utf-8")
        self.server = subprocess.Popen(
            [self.args.bin], env=env, stdout=log, stderr=subprocess.STDOUT, start_new_session=True
        )
        deadline = time.time() + 40
        while time.time() < deadline:
            if http("/healthz", timeout=2)[0] == 200:
                return True
            if self.server.poll() is not None:
                return False
            time.sleep(0.5)
        return http("/healthz", timeout=2)[0] == 200

    def stop_server(self):
        if not self.server:
            return
        try:
            os.killpg(os.getpgid(self.server.pid), signal.SIGKILL)
        except ProcessLookupError:
            pass
        self.server.wait(timeout=10)
        self.server = None
        deadline = time.time() + 10
        while time.time() < deadline and port_open("127.0.0.1", 8001):
            time.sleep(0.2)

    def start_redis(self, persist: bool = True) -> bool:
        subprocess.run([self.args.redis_cli, "-p", "6379", "shutdown", "nosave"], capture_output=True)
        time.sleep(0.4)
        cmd = [
            self.args.redis_server,
            "--port", "6379",
            "--bind", "127.0.0.1",
            "--daemonize", "yes",
            "--dir", "/tmp/redis-data",
            "--appendonly", "no",
            "--logfile", "/tmp/redis.log",
        ]
        if persist:
            cmd += ["--dbfilename", "e2e.rdb", "--save", ""]
        else:
            cmd += ["--save", ""]
        # Redis refuses to boot under an unknown locale, so pin LC_ALL for the daemon.
        subprocess.run(cmd, check=True, env={**os.environ, "LC_ALL": "C", "LANG": "C"})
        deadline = time.time() + 10
        while time.time() < deadline and not port_open("127.0.0.1", 6379):
            time.sleep(0.2)
        return port_open("127.0.0.1", 6379)

    def stop_redis(self, save: bool = True) -> bool:
        subprocess.run(
            [self.args.redis_cli, "-p", "6379", "shutdown", "save" if save else "nosave"],
            capture_output=True,
        )
        deadline = time.time() + 10
        while time.time() < deadline and port_open("127.0.0.1", 6379):
            time.sleep(0.2)
        return not port_open("127.0.0.1", 6379)

    def redis(self, *argv) -> str:
        # The limiter lives in RATE_LIMIT_REDIS_DB (1), not the default DB 0.
        result = subprocess.run(
            [self.args.redis_cli, "-p", "6379", "-n", "1", *argv], capture_output=True, text=True
        )
        return result.stdout.strip()


CASES = []


def case(case_id: str, title: str, fn):
    started = time.time()
    try:
        detail = fn() or {}
        CASES.append({"id": case_id, "title": title, "status": "PASS", "ms": int((time.time() - started) * 1000), "detail": detail})
        print(f"[PASS] {case_id} {title}")
    except AssertionError as error:
        CASES.append({"id": case_id, "title": title, "status": "FAIL", "ms": int((time.time() - started) * 1000), "error": str(error)})
        print(f"[FAIL] {case_id} {title} — {error}")


def probes_ok(prefix: str) -> dict:
    rows = {}
    for path in PROBES:
        status, _ = http(path)
        rows[path] = status
        assert status == 200, f"{prefix}: {path} 期望 200，实际 {status}"
    return rows


def auth_traffic(times: int) -> list[int]:
    statuses = []
    for _ in range(times):
        status, _ = http(
            LOGIN,
            payload={"organizationSlug": "built-in", "username": "e2e-probe-nonexistent", "password": "x"},
        )
        statuses.append(status)
    return statuses


def admin_login() -> int:
    """Establish a real admin session so business assertions run past authentication."""
    # Double-submit CSRF cookie is issued by a safe GET before any mutating call.
    http("/api/v1/auth/captcha-status?organizationId=built-in")
    for attempt in range(3):
        status, body = http(
            LOGIN,
            payload={"organizationSlug": "built-in", "username": "admin", "password": "GuliangE2E@2026!x"},
        )
        if status == 401:
            status, body = http(
                LOGIN,
                payload={"organizationSlug": "built-in", "username": "admin", "password": "Guliang@2026"},
            )
        if status == 429:
            time.sleep(1.5)
            continue
        if status == 200 and '"needUpdatePassword":true' in body.replace(" ", ""):
            http(
                "/api/v1/auth/password/change",
                payload={"oldPassword": "Guliang@2026", "newPassword": "GuliangE2E@2026!x"},
            )
            COOKIES.clear()
            status, _ = http(
                LOGIN,
                payload={"organizationSlug": "built-in", "username": "admin", "password": "GuliangE2E@2026!x"},
            )
        return status
    return status


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--bin", required=True)
    parser.add_argument("--env-file", required=True)
    parser.add_argument("--redis-server", required=True)
    parser.add_argument("--redis-cli", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--runs", type=int, default=6)
    args = parser.parse_args()

    stack = Stack(args)
    Path("/tmp/redis-data").mkdir(parents=True, exist_ok=True)
    stack.stop_server()

    redis_env = {
        "RATE_LIMIT_REDIS_ADDR": "127.0.0.1:6379",
        "RATE_LIMIT_REDIS_DB": "1",
        "RATE_LIMIT_REDIS_FAILURE_MODE": "reject",
    }
    local_env = {
        **redis_env,
        "RATE_LIMIT_REDIS_FAILURE_MODE": "local",
        "RATE_LIMIT_AUTH_RATE": "1",
        "RATE_LIMIT_AUTH_BURST": "2",
        "RATE_LIMIT_GLOBAL_RATE": "1",
        "RATE_LIMIT_GLOBAL_BURST": "2",
        "RATE_LIMIT_PER_IP_REQUESTS": "2",
        "RATE_LIMIT_PER_IP_WINDOW": "60",
    }
    snapshot = {}

    try:
        # ---- probe-01: Redis up ------------------------------------------------
        case("probe-01", "S1 Redis 正常：探针 200 且限流走 Redis 共享键", lambda: s1(stack, snapshot))
        # ---- probe-02: runtime outage -----------------------------------------
        case("probe-02", "S2 Redis 运行期全宕：探针 200（/readyz 降级），业务 fail-close 429", lambda: s2(stack))
        # ---- probe-03: cold start while down ----------------------------------
        case("probe-03", "S3 Redis 宕机冷启动：进程仍监听（不 CrashLoop），探针 200", lambda: s3(stack))
        # ---- probe-04: cold start business posture ----------------------------
        case("probe-04", "S4 Redis 宕机冷启动：默认 reject 下业务 fail-close 429", lambda: s4())
        # ---- probe-05: local fallback mode ------------------------------------
        case("probe-05", "S5 RATE_LIMIT_REDIS_FAILURE_MODE=local：Redis 宕机仍限流，探针 200", lambda: s5(stack, args.runs))
        # ---- probe-06: recovery keeps shared keys -----------------------------
        case("probe-06", "S6 Redis 恢复：停机前共享 rate:* 键不被重置", lambda: s6(stack, snapshot))
    finally:
        stack.stop_server()
        stack.start_redis(persist=True)

    totals = {
        "cases": len(CASES),
        "passed": sum(1 for row in CASES if row["status"] == "PASS"),
        "failed": sum(1 for row in CASES if row["status"] == "FAIL"),
    }
    out = {
        "baseUrl": BASE,
        "mode": "probe-matrix",
        "startedAt": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        "totals": totals,
        "cases": CASES,
    }
    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text(json.dumps(out, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"\n结果写入 {out_path}")
    print(f"合计 {totals['cases']} 例：通过 {totals['passed']}，失败 {totals['failed']}")
    return 0 if totals["failed"] == 0 else 1


def s1(stack: Stack, snapshot: dict):
    assert stack.start_redis(persist=True), "S1: Redis 未能启动"
    stack.redis("-n", "1", "flushdb")
    assert stack.start_server(REDIS_ENV, "server-s1"), "S1: 服务未能启动"
    probes = probes_ok("S1")
    assert admin_login() == 200, "S1: 管理员登录失败，业务断言无法越过认证层"
    statuses = auth_traffic(3)
    assert any(code in (401, 403, 429) for code in statuses), f"S1: 登录夹具异常 {statuses}"
    keys = [key for key in stack.redis("keys", "rate:*").splitlines() if key]
    assert keys, "S1: 未产生共享 rate:* 键（限流未走 Redis 后端）"
    key = keys[0]
    snapshot["key"] = key
    snapshot["last_time"] = stack.redis("hget", key, "last_time")
    business = http(BUSINESS)[0]
    assert business == 200, f"S1: 已认证业务接口期望 200，实际 {business}"
    return {"probes": probes, "rateKeys": len(keys), "sample": snapshot, "business": business}


def redis_env_for(stack: Stack) -> dict:
    return REDIS_ENV


def s2(stack: Stack):
    assert stack.redis("save") == "OK", "S2: Redis 快照失败"
    assert stack.stop_redis(save=True), "S2: Redis 未能停止"
    time.sleep(1.5)
    probes = probes_ok("S2")
    _, ready_body = http("/readyz")
    degraded = "degrad" in ready_body.lower()
    attempts = [http(BUSINESS, timeout=10)[0] for _ in range(3)]
    assert all(code == 429 for code in attempts), f"S2: fail-close 期望业务 429，实际 {attempts}"
    assert degraded, f"S2: /readyz 200 但缺少 degraded 标记，body={ready_body[:200]}"
    return {"probes": probes, "business": attempts, "readyzDegraded": degraded}


def s3(stack: Stack):
    stack.stop_server()
    started = stack.start_server(redis_env_for(stack), "server-s3")
    assert started, "S3: Redis 宕机时进程未监听（CrashLoop 风险）"
    probes = probes_ok("S3")
    return {"listening": True, "probes": probes}


def s4():
    # 默认 reject：Redis 不可用（含启动时不可用）业务必须 fail-close 429；
    # 本地配额只在 RATE_LIMIT_REDIS_FAILURE_MODE=local 时适用（probe-05）。
    attempts = [http(BUSINESS, timeout=10)[0] for _ in range(3)]
    assert all(code == 429 for code in attempts), (
        f"S4: 默认 reject 下冷启动业务应 fail-close 429，实际 {attempts}"
    )
    return {"business": attempts}


def s5(stack: Stack, runs: int):
    if not port_open("127.0.0.1", 8001):
        assert stack.start_server({"RATE_LIMIT_REDIS_ADDR": "127.0.0.1:6379", "RATE_LIMIT_REDIS_DB": "1"}, "server-s5"), "S5: 服务未能启动"
    env = {
        "RATE_LIMIT_REDIS_ADDR": "127.0.0.1:6379",
        "RATE_LIMIT_REDIS_DB": "1",
        "RATE_LIMIT_REDIS_FAILURE_MODE": "local",
        "RATE_LIMIT_AUTH_RATE": "1",
        "RATE_LIMIT_AUTH_BURST": "2",
        "RATE_LIMIT_GLOBAL_RATE": "1",
        "RATE_LIMIT_GLOBAL_BURST": "2",
        "RATE_LIMIT_PER_IP_REQUESTS": "2",
        "RATE_LIMIT_PER_IP_WINDOW": "60",
    }
    stack.stop_server()
    assert stack.start_server(env, "server-s5"), "S5: local 模式未能启动"
    admin_login()
    statuses = auth_traffic(runs)
    business = [http(BUSINESS, timeout=10)[0] for _ in range(runs)]
    limits = [code for code in statuses + business if code == 429]
    assert limits, f"S5: local 模式下未触发本地限流，auth={statuses} business={business}"
    probes = probes_ok("S5")
    return {"auth": statuses, "business": business, "probes": probes}


def s6(stack: Stack, snapshot: dict):
    assert stack.start_redis(persist=True), "S6: Redis 未能恢复"
    time.sleep(1)
    restored = [key for key in stack.redis("keys", "rate:*").splitlines() if key]
    expected = snapshot.get("key")
    if expected:
        assert expected in restored, f"S6: 恢复后丢失停机前的共享键 {expected}（现有 {restored[:5]}）"
    for _ in range(3):
        http(BUSINESS, timeout=10)
    key = expected or (restored[0] if restored else "")
    assert key, "S6: 恢复后没有共享限流键"
    before = {"tokens": stack.redis("hget", key, "tokens"), "last_time": stack.redis("hget", key, "last_time")}
    assert stack.stop_redis(save=True), "S6: Redis 未能带快照停止"
    assert stack.start_redis(persist=True), "S6: Redis 未能从快照恢复"
    time.sleep(0.5)
    after = {"tokens": stack.redis("hget", key, "tokens"), "last_time": stack.redis("hget", key, "last_time")}
    assert after["last_time"], f"S6: 恢复后共享键丢失：{key}"
    assert after["last_time"] == before["last_time"], (
        f"S6: 共享键被重置（last_time {before['last_time']} -> {after['last_time']}）"
    )
    probes = probes_ok("S6")
    return {"key": key, "before": before, "after": after, "probes": probes}


if __name__ == "__main__":
    raise SystemExit(main())
