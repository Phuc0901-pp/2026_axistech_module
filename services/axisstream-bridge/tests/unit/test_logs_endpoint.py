"""Unit tests for the redacted Python Bridge /api/v1/logs endpoint."""

from __future__ import annotations

import logging

from fastapi.testclient import TestClient

from axisstream_bridge.core.config import BridgeSettings
from axisstream_bridge.interfaces.api.app import create_app


def test_api_v1_logs_requires_api_key_and_redacts_secrets() -> None:
    cfg = BridgeSettings(
        mode="demo",
        inbound_api_key="test-bridge-log-key",
        encryption_key="test-bridge-enc-key-32-bytes-ok!",
        sqlite_path=":memory:",
    )
    app = create_app(cfg, enable_background_sync=False)
    client = TestClient(app)

    # Without API key -> 401
    unauth = client.get("/api/v1/logs")
    assert unauth.status_code == 401

    # Emit a log carrying sensitive extra fields and inline Bearer secret
    log = logging.getLogger("axisstream_bridge.test_logs")
    log.warning(
        "upstream call Authorization: Bearer super-secret-tok",
        extra={
            "password": "my-clear-password",
            "api_key": "raw-api-key-val",
            "endpoint": "/health/ready",
        },
    )

    resp = client.get(
        "/api/v1/logs?limit=100",
        headers={"X-API-Key": "test-bridge-log-key"},
    )
    assert resp.status_code == 200
    body = resp.json()
    assert body["service"] == "python-bridge"
    assert body["count"] >= 1

    text = resp.text
    assert "super-secret-tok" not in text
    assert "my-clear-password" not in text
    assert "raw-api-key-val" not in text
    assert "[REDACTED]" in text
    matched = [it for it in body["items"] if "upstream call" in it.get("message", "")]
    assert matched
    assert matched[-1]["level"] == "WARNING"
    assert matched[-1]["fields"]["endpoint"] == "/health/ready"
    assert matched[-1]["fields"]["password"] == "[REDACTED]"
    assert matched[-1]["fields"]["api_key"] == "[REDACTED]"
