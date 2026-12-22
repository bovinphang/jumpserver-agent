"""按任务和目标排队，发送前持久化请求标识。"""

import sqlite3
import time
from collections import deque
from contextlib import closing, suppress
from dataclasses import dataclass, field
from threading import Condition
from uuid import uuid4


@dataclass
class Slot:
    waiting: deque = field(default_factory=deque)
    used: float = 0
    machine: dict | None = None
    conn: object = None

    def drop(self):
        if self.conn is not None:
            with suppress(Exception):
                self.conn.close()
            self.conn = None


def normalize(data):
    req = dict(data)
    op = req["op"]
    fields = {"op", "machine", "task_id", "request_id"}
    if op == "exec":
        fields.update(("query", "command", "script", "timeout", "sudo"))
        if (
            sum(k in req for k in ("query", "command", "script")) != 1
            or type(req.get("sudo", False)) != bool
        ):
            raise ValueError
        timeout = req.get("timeout", 300)
        if type(timeout) != int or not 1 <= timeout <= 86400:
            raise ValueError
    elif op not in ("list", "connect", "status", "disconnect"):
        raise ValueError
    if req.keys() - fields:
        raise ValueError
    if op in ("status", "disconnect") and "task_id" not in req:
        raise ValueError
    if op != "list" and "machine" not in req:
        raise ValueError
    for k, v in req.items():
        if k in ("timeout", "sudo"):
            continue
        if not isinstance(v, str) or not v.strip() or "\0" in v:
            raise ValueError
        if k not in ("command", "script") and (len(v) > 128 or not v.isprintable()):
            raise ValueError
    for key in ("task_id", "request_id"):
        req.setdefault(key, uuid4().hex)
    return req


def response(req, status, **extra):
    return {
        "task_id": req.get("task_id"),
        "request_id": req.get("request_id"),
        "machine": req.get("machine"),
        "status": status,
        "exit_code": None,
        "output": "",
        "truncated": False,
    } | extra


class Sessions:
    def __init__(self, home, load, factory, authorize):
        home.mkdir(exist_ok=True, parents=True)
        self.db = home / "requests.sqlite3"
        with closing(sqlite3.connect(self.db)) as db:
            db.execute(
                "CREATE TABLE IF NOT EXISTS requests (id TEXT PRIMARY KEY, done INTEGER DEFAULT 0)"
            )
            if "task" not in {
                row[1] for row in db.execute("PRAGMA table_info(requests)")
            }:
                db.executescript(
                    "BEGIN; ALTER TABLE requests ADD COLUMN task TEXT; ALTER TABLE requests ADD COLUMN machine TEXT; COMMIT;"
                )
        self.load, self.factory, self.authorize = load, factory, authorize
        self.clock = time.monotonic
        self.cv = Condition()
        self.slots = {}

    def reap(self, seconds):
        with self.cv:
            for key, s in list(self.slots.items()):
                if not s.waiting and self.clock() - s.used >= seconds:
                    s.drop()
                    del self.slots[key]
            return not self.slots

    def handle(self, data):
        req = {}
        try:
            req = normalize(data)
            if req["op"] == "list":
                from .inventory import list_machines

                return response(req, "completed", machines=list_machines())
            deadline = self.clock() + req.get("timeout", 300)
            key = req["task_id"], self.load(req["machine"])["id"]
            ticket = object()
            with self.cv:
                slot = self.slots.setdefault(key, Slot())
                slot.waiting.append(ticket)
                self.cv.wait_for(lambda: slot.waiting[0] is ticket)
            try:
                return self.run(slot, req, key[1], deadline)
            finally:
                with self.cv:
                    slot.used = self.clock()
                    slot.waiting.popleft()
                    if not slot.waiting and slot.conn is None:
                        del self.slots[key]
                    self.cv.notify_all()
        except EOFError:
            return response(req, "cancelled")
        except TimeoutError:
            return response(req, "expired")
        except PermissionError as exc:
            from .transport import VerificationError

            if isinstance(exc, VerificationError):
                return response(
                    req, "denied", error="verification_failed", message=str(exc)
                )
            return response(req, "denied")
        except Exception as exc:  # noqa: BLE001 - 只向客户端返回脱敏错误类型
            status = getattr(exc, "status", None)
            if status not in ("expired", "cancelled", "denied"):
                status = "failed"
            return response(req, status, error=type(exc).__name__)

    def run(self, s, r, mid, deadline):
        m = self.load(r["machine"])
        if m["id"] != mid:
            raise ValueError
        if s.conn and (s.machine != m or not s.conn.alive() or r["op"] == "disconnect"):
            s.drop()
        if r["op"] in ("status", "disconnect"):
            with closing(sqlite3.connect(self.db)) as db:
                record = db.execute(
                    "SELECT done FROM requests WHERE id=? AND task=? AND machine=?",
                    (r["request_id"], r["task_id"], mid),
                ).fetchone()
            return response(
                r,
                "completed",
                connected=s.conn is not None,
                request_state={1: "completed", 0: "outcome_unknown", -1: "not_sent"}[
                    record[0]
                ]
                if record
                else "unknown",
                identity=s.conn.identity if s.conn else None,
            )
        if self.clock() >= deadline:
            return response(r, "expired")
        if not s.conn:
            try:
                s.conn = self.factory(m)
            except Exception as exc:
                from .transport import CredentialsChanged

                if not isinstance(exc, CredentialsChanged):
                    raise
                m = self.load(r["machine"])
                if m["id"] != mid:
                    raise ValueError
                s.conn = self.factory(m)
            s.machine = m.copy()
        if self.load(r["machine"]) != m:
            s.drop()
            raise ValueError
        if r["op"] == "connect":
            return response(r, "completed", connected=True, identity=s.conn.identity)
        command, sudo = self.authorize(m, r, s.conn.identity)
        if self.load(r["machine"]) != m or not s.conn.alive():
            s.drop()
            raise ValueError
        if self.clock() >= deadline:
            return response(r, "expired")
        rid = (r["request_id"],)
        with closing(sqlite3.connect(self.db)) as db:
            with db:
                if not db.execute(
                    "INSERT OR IGNORE INTO requests(id,task,machine) VALUES (?,?,?)",
                    (*rid, r["task_id"], mid),
                ).rowcount:
                    done = db.execute(
                        "SELECT done FROM requests WHERE id=?", rid
                    ).fetchone()[0]
                    return response(
                        r,
                        "failed" if done else "outcome_unknown",
                        error="duplicate_request",
                    )
            # SQLite 获取写锁时可能等待。确认请求仍然有效再发送。
            try:
                valid = self.load(r["machine"]) == m and s.conn.alive()
                remaining = deadline - self.clock()
            except (OSError, ValueError, TypeError):
                valid, remaining = False, 0
            if not valid or remaining <= 0:
                with db:
                    db.execute("UPDATE requests SET done=-1 WHERE id=?", rid)
                if not valid:
                    s.drop()
                return response(r, "expired" if valid else "failed", error="not_sent")
            try:
                result = s.conn.execute(command, sudo=sudo, timeout=remaining)
                if result.get("exit_code") is None:
                    raise OSError
                with db:
                    db.execute("UPDATE requests SET done=1 WHERE id=?", rid)
                return response(r, "completed", **result)
            except Exception:  # noqa: BLE001 - 发送后异常必须报告结果未知
                s.drop()
                return response(r, "outcome_unknown")
