"""PayloadFox Python SDK: publish events, fetch them back, and survive transient
failures with bounded retries. Mirrors packages/sdk-go (same API contract).
Standard library only (urllib) — no third-party dependencies.
"""

import json
import random
import time
import urllib.error
import urllib.request

__all__ = ["ApiError", "PayloadFox"]


class ApiError(Exception):
    """HTTP/API failure. status 0 = network error (always retryable)."""

    def __init__(self, status, message, retryable=False):
        super().__init__("payloadfox: http %s: %s" % (status, message))
        self.status = status
        self.message = message
        self.retryable = retryable


def _backoff_seconds(attempt):
    ms = min(200 * (2 ** attempt), 5000)
    return ms / 1000.0 * (0.8 + 0.4 * random.random())


def _retry_after_seconds(value, attempt):
    try:
        n = int(str(value or "").strip())
        if 0 < n <= 300:
            return float(n)
    except (ValueError, TypeError):
        pass
    return _backoff_seconds(attempt)


def _error_message(status, raw):
    text = (raw or "")[:1024].strip()
    if text:
        try:
            parsed = json.loads(text)
            if isinstance(parsed.get("error"), str):
                return parsed["error"]
        except (ValueError, AttributeError):
            pass
        return text
    return "http %s" % status


class PayloadFox:
    def __init__(self, base_url, api_key="", timeout=10.0, max_retries=3):
        if not base_url:
            raise ValueError("payloadfox: base_url required")
        self.base_url = str(base_url).rstrip("/")
        self.api_key = api_key or ""
        self.timeout = timeout if timeout and timeout > 0 else 10.0
        self.max_retries = max_retries if isinstance(max_retries, int) and max_retries >= 0 else 3

    def _request(self, path, method="GET", body=None, headers=None):
        data = None
        heads = dict(headers or {})
        if body is not None:
            data = json.dumps(body).encode("utf-8")
            heads.setdefault("Content-Type", "application/json")
        req = urllib.request.Request(self.base_url + path, data=data, headers=heads, method=method)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                return resp.status, dict(resp.headers), resp.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as e:
            raw = e.read().decode("utf-8", "replace")
            return e.code, dict(e.headers or {}), raw

    def _call(self, path, method, body, headers, expect):
        last = ApiError(0, "unreachable", True)
        for attempt in range(self.max_retries + 1):
            try:
                status, resp_headers, raw = self._request(path, method, body, headers)
            except Exception as e:  # network error / timeout: retryable
                last = ApiError(0, str(e) or "network error", True)
                if attempt >= self.max_retries:
                    raise last
                time.sleep(_backoff_seconds(attempt))
                continue
            if status == 429 or status >= 500:
                last = ApiError(status, _error_message(status, raw), True)
                if attempt >= self.max_retries:
                    raise last
                retry_after = None
                for k, v in resp_headers.items():
                    if k.lower() == "retry-after":
                        retry_after = v
                        break
                time.sleep(_retry_after_seconds(retry_after, attempt))
                continue
            if status != expect:
                raise ApiError(status, _error_message(status, raw), False)
            return json.loads(raw) if raw.strip() else {}
        raise last

    def publish_event(self, source_key, event=None):
        """POST /v1/sources/{key}/events. A duplicate idempotency key returns
        the stored event with status "duplicate" and no error."""
        event = event or {}
        headers = {}
        if event.get("idempotency_key"):
            headers["Idempotency-Key"] = event["idempotency_key"]
        if event.get("type"):
            headers["X-PayloadFox-Event-Type"] = event["type"]
        return self._call("/v1/sources/%s/events" % source_key, "POST",
                          event.get("data") if event.get("data") is not None else {},
                          headers, 202)

    def get_event(self, event_id):
        """GET /v1/events/{id} (requires an env-scoped management key)."""
        headers = {}
        if self.api_key:
            headers["Authorization"] = "Bearer %s" % self.api_key
        return self._call("/v1/events/%s" % event_id, "GET", None, headers, 200)
