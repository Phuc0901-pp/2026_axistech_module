"""Unit tests for SQLite periodic pruning of expired dedup keys, outbox rows, and telemetry history."""

from __future__ import annotations

from datetime import datetime, timedelta, timezone
from types import SimpleNamespace

from axisstream_bridge.infrastructure.storage.state_store import SqliteStateStore


def test_sqlite_prune_old_records_keeps_recent_and_pending() -> None:
    store = SqliteStateStore(":memory:")
    now = datetime.now(timezone.utc)
    old_iso = (now - timedelta(days=120)).isoformat()
    recent_iso = (now - timedelta(days=1)).isoformat()

    # Seed old and fresh dedup keys
    with store._lock, store._conn:
        store._conn.execute(
            "INSERT INTO dedup_keys(dedup_hash, created_at) VALUES (?, ?), (?, ?)",
            ("old-hash", old_iso, "new-hash", recent_iso),
        )
        store._conn.execute(
            """
            INSERT INTO outbox_events(event_id, event_type, payload_json, status, retry_count, last_error, created_at, updated_at)
            VALUES ('old-deliv', 'T', '{}', 'DELIVERED', 0, '', ?, ?),
                   ('old-pend',  'T', '{}', 'PENDING',   0, '', ?, ?),
                   ('new-deliv', 'T', '{}', 'DELIVERED', 0, '', ?, ?)
            """,
            (old_iso, old_iso, old_iso, old_iso, recent_iso, recent_iso),
        )

    store.save_telemetry_readings(
        "p1",
        [
            SimpleNamespace(
                device_id="d1",
                external_id="EXT1",
                source_code="weather",
                metric="temperature",
                depth_level=None,
                value=25.0,
                unit="°C",
                timestamp_utc=now - timedelta(days=120),
            ),
            SimpleNamespace(
                device_id="d1",
                external_id="EXT1",
                source_code="weather",
                metric="temperature",
                depth_level=None,
                value=30.0,
                unit="°C",
                timestamp_utc=now - timedelta(hours=2),
            ),
        ],
    )

    stats = store.prune_old_records(dedup_days=30, outbox_days=7, history_days=90)
    assert stats == {"dedup_deleted": 1, "outbox_deleted": 1, "history_deleted": 1}

    hist = store.query_telemetry_history("p1", device_id="d1", hours=24)
    assert len(hist) == 1
    assert hist[0]["value"] == 30.0

    assert store.get_outbox_event("old-deliv") is None
    assert store.get_outbox_event("old-pend") is not None
    assert store.get_outbox_event("new-deliv") is not None
    store.close()
