"""本地会话服务。"""

import os
import time
from threading import Lock, Thread

from . import inventory, ipc, policy, transport
from .sessions import Sessions


def serve():
    path, sid = ipc.endpoint()
    pipe = ipc.pipe
    attr = ipc.attributes(sid)
    session_idle = int(os.getenv("JSA_SESSION_IDLE", "600"))
    service_idle = int(os.getenv("JSA_SERVICE_IDLE", "60"))
    dialogs = Lock()

    def authorize(m, r, user):
        if m["policy"] == "confirm" and ("query" not in r or r.get("sudo")):
            with dialogs:
                return policy.authorize(m, r, user)
        return policy.authorize(m, r, user)

    sessions = Sessions(
        inventory.home(), inventory.load, transport.Transport, authorize
    )

    def worker(h):
        try:
            request = ipc.receive(h)
            from .registration import current_task

            current_task.set(str(request.get("task_id", ""))[:128])
            ipc.send(h, sessions.handle(request), 32 << 20)
            ipc.file.FlushFileBuffers(h)
        except (ValueError, EOFError, OSError, ipc.pywintypes.error):
            return
        finally:
            h.Close()

    active = []
    idle = None
    while True:
        h = pipe.CreateNamedPipe(
            path,
            pipe.PIPE_ACCESS_DUPLEX,
            pipe.PIPE_NOWAIT | pipe.PIPE_REJECT_REMOTE_CLIENTS,
            255,
            65536,
            65536,
            1000,
            attr,
        )
        while True:
            try:
                pipe.ConnectNamedPipe(h, None)
            except ipc.pywintypes.error as e:
                if e.winerror == 536:
                    active = [t for t in active if t.is_alive()]
                    if sessions.reap(session_idle) and not active:
                        idle = idle or time.monotonic()
                        if time.monotonic() - idle >= service_idle:
                            h.Close()
                            return
                    else:
                        idle = None
                    time.sleep(0.025)
                    continue
                if e.winerror != 535:
                    raise
            break
        idle = None
        pipe.SetNamedPipeHandleState(h, pipe.PIPE_WAIT, None, None)
        t = Thread(target=worker, args=(h,))
        active.append(t)
        t.start()


if __name__ == "__main__":
    with ipc.lock("daemon.lock"):
        serve()
