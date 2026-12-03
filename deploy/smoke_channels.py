#!/usr/bin/env python3
"""Send a few short requests through the local sub2api gateway.

Reads the admin login from deploy/.env, reuses an API key already bound to
each group, and creates one only when that group has none. Prints status,
latency, a short reply, and the latest usage rows. Does not print full keys.
"""

import json
import os
import sys
import time
import urllib.error
import urllib.request

BASE_URL = os.environ.get("SUB2API_BASE_URL", "http://127.0.0.1:8080")
ENV_PATH = os.path.join(os.path.dirname(os.path.abspath(__file__)), ".env")
REQUEST_TIMEOUT = 90
MAX_TOKENS = 80

CASES = [
    {
        "group_id": 11,
        "group_name": "Codex Pro",
        "protocol": "openai",
        "model": "gpt-6-astra",
        "prompts": ["用一句话介绍你自己。", "1+1 等于几？只回答数字。"],
    },
    {
        "group_id": 10,
        "group_name": "Codex",
        "protocol": "openai",
        "model": "gpt-6-astra",
        "prompts": ["用六个字说今天天气。"],
    },
    {
        "group_id": 12,
        "group_name": "Claude",
        "protocol": "anthropic",
        "model": "claude-sonnet-4-6",
        "prompts": ["用一句话介绍你自己。", "把 hello 翻译成中文。"],
    },
    {
        "group_id": 15,
        "group_name": "DeepSeek",
        "protocol": "openai",
        "model": "deepseek-flash",
        "prompts": ["用一句话介绍你自己。"],
    },
    {
        "group_id": 15,
        "group_name": "DeepSeek",
        "protocol": "openai",
        "model": "deepseek-v4-pro",
        "prompts": ["1+1 等于几？只回答数字。"],
    },
]


def load_env(path):
    values = {}
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            line = line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            key, value = line.split("=", 1)
            values[key] = value
    return values


def request_json(method, url, body=None, headers=None, timeout=REQUEST_TIMEOUT):
    data = None if body is None else json.dumps(body).encode()
    req_headers = {"Content-Type": "application/json"}
    if headers:
        req_headers.update(headers)
    request = urllib.request.Request(url, data=data, headers=req_headers, method=method)
    started = time.monotonic()
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            raw = response.read().decode(errors="replace")
            elapsed = time.monotonic() - started
            payload = json.loads(raw) if raw else {}
            return response.status, payload, elapsed, ""
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode(errors="replace")
        elapsed = time.monotonic() - started
        try:
            payload = json.loads(raw) if raw else {}
        except json.JSONDecodeError:
            payload = {"raw": raw[:500]}
        return exc.code, payload, elapsed, raw[:500]
    except Exception as exc:
        elapsed = time.monotonic() - started
        return 0, {}, elapsed, str(exc)


def login(env):
    status, payload, _, error = request_json(
        "POST",
        BASE_URL + "/api/v1/auth/login",
        {"email": env["ADMIN_EMAIL"], "password": env["ADMIN_PASSWORD"]},
    )
    if status != 200:
        raise SystemExit("admin login failed: %s %s" % (status, error or payload))
    return payload["data"]["access_token"]


def auth_headers(token):
    return {"Authorization": "Bearer " + token}


def list_keys(token):
    status, payload, _, error = request_json(
        "GET", BASE_URL + "/api/v1/keys?page=1&page_size=100", headers=auth_headers(token)
    )
    if status != 200:
        raise SystemExit("list keys failed: %s %s" % (status, error or payload))
    data = payload.get("data")
    if isinstance(data, dict):
        return data.get("items") or data.get("list") or []
    if isinstance(data, list):
        return data
    return []


def ensure_key(token, keys, group_id, group_name):
    for item in keys:
        if item.get("group_id") == group_id and item.get("status") == "active" and item.get("key"):
            return item["key"], item.get("name") or "", False
    status, payload, _, error = request_json(
        "POST",
        BASE_URL + "/api/v1/keys",
        {"name": "smoke-" + group_name.lower().replace(" ", "-"), "group_id": group_id},
        auth_headers(token),
    )
    if status != 200:
        raise SystemExit("create key for %s failed: %s %s" % (group_name, status, error or payload))
    created = payload.get("data") or {}
    key = created.get("key")
    if not key:
        raise SystemExit("create key for %s returned no key" % group_name)
    keys.append(created)
    return key, created.get("name") or "", True


def reply_text(protocol, payload):
    if protocol == "anthropic":
        parts = []
        for block in payload.get("content") or []:
            if isinstance(block, dict) and block.get("type") == "text":
                parts.append(block.get("text") or "")
        return "".join(parts).strip()
    choices = payload.get("choices") or []
    if choices:
        message = choices[0].get("message") or {}
        content = str(message.get("content") or "").strip()
        if content:
            return content
        return str(message.get("reasoning_content") or "").strip()
    return ""


def usage_counts(protocol, payload):
    usage = payload.get("usage") or {}
    if protocol == "anthropic":
        return usage.get("input_tokens"), usage.get("output_tokens")
    return usage.get("prompt_tokens"), usage.get("completion_tokens")


def error_message(payload, fallback):
    if isinstance(payload, dict):
        error = payload.get("error")
        if isinstance(error, dict):
            return str(error.get("message") or error)[:240]
        if error:
            return str(error)[:240]
        message = payload.get("message")
        if message:
            return str(message)[:240]
    return (fallback or "")[:240]


def run_case(api_key, case, prompt):
    if case["protocol"] == "anthropic":
        url = BASE_URL + "/v1/messages"
        body = {
            "model": case["model"],
            "max_tokens": MAX_TOKENS,
            "messages": [{"role": "user", "content": prompt}],
        }
    else:
        url = BASE_URL + "/v1/chat/completions"
        body = {
            "model": case["model"],
            "max_tokens": MAX_TOKENS,
            "messages": [{"role": "user", "content": prompt}],
        }
    status, payload, elapsed, raw = request_json(
        "POST", url, body, {"Authorization": "Bearer " + api_key}
    )
    text = reply_text(case["protocol"], payload) if status == 200 else ""
    input_tokens, output_tokens = usage_counts(case["protocol"], payload) if status == 200 else (None, None)
    return {
        "group": case["group_name"],
        "model": case["model"],
        "prompt": prompt,
        "http": status,
        "seconds": round(elapsed, 2),
        "input_tokens": input_tokens,
        "output_tokens": output_tokens,
        "reply": text.replace("\n", " ")[:80],
        "error": "" if status == 200 else error_message(payload, raw),
    }


def print_result(result):
    print(
        "%s | %s | http=%s | %.2fs | in=%s out=%s"
        % (
            result["group"],
            result["model"],
            result["http"],
            result["seconds"],
            result["input_tokens"],
            result["output_tokens"],
        )
    )
    print("  ask: %s" % result["prompt"])
    if result["reply"]:
        print("  reply: %s" % result["reply"])
    if result["error"]:
        print("  error: %s" % result["error"])


def print_recent_usage(token):
    status, payload, _, error = request_json(
        "GET",
        BASE_URL + "/api/v1/usage?page=1&page_size=12&sort_by=created_at&sort_order=desc",
        headers=auth_headers(token),
    )
    if status != 200:
        print("usage query failed: %s %s" % (status, error or payload))
        return
    data = payload.get("data")
    items = []
    if isinstance(data, dict):
        items = data.get("items") or data.get("list") or []
    elif isinstance(data, list):
        items = data
    print("\n最近用量")
    if not items:
        print("  没有查到用量记录")
        return
    for item in items[:12]:
        print(
            "  %s | %s | in=%s out=%s | cost=%s | actual=%s"
            % (
                item.get("group_name") or item.get("group_id"),
                item.get("model") or item.get("requested_model"),
                item.get("input_tokens"),
                item.get("output_tokens"),
                item.get("total_cost"),
                item.get("actual_cost"),
            )
        )


def main():
    env = load_env(ENV_PATH)
    token = login(env)
    keys = list_keys(token)
    key_cache = {}
    results = []
    for case in CASES:
        group_id = case["group_id"]
        if group_id not in key_cache:
            api_key, key_name, created = ensure_key(token, keys, group_id, case["group_name"])
            key_cache[group_id] = api_key
            print(
                "%s 使用%s Key %s（%s）"
                % (case["group_name"], "新建" if created else "已有", key_name, api_key[:10])
            )
        for prompt in case["prompts"]:
            result = run_case(key_cache[group_id], case, prompt)
            results.append(result)
            print_result(result)
    ok = sum(1 for item in results if item["http"] == 200)
    print("\n完成 %s/%s" % (ok, len(results)))
    print_recent_usage(token)
    return 0 if ok == len(results) else 1


if __name__ == "__main__":
    sys.exit(main())
