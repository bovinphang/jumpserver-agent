"""本地登记和 Agent 调用入口。"""

import argparse
import json
import sys
import uuid
from pathlib import Path


def invoke(op, machine=None, task_id=None, **options):
    from . import ipc

    request = dict(op=op, machine=machine, task_id=task_id, **options)
    request.setdefault("request_id", uuid.uuid4().hex)
    return ipc.call({k: v for k, v in request.items() if v is not None})


def parser():
    cli = argparse.ArgumentParser(prog="jsa", description=__doc__)
    ops = cli.add_subparsers(dest="op", required=True)
    for op in ("add", "edit", "list", "connect", "exec", "status", "disconnect"):
        sub = ops.add_parser(op)
        if op == "list":
            continue
        sub.add_argument("machine", help="已登记的机器别名")
        if op == "status":
            sub.add_argument("--request", dest="request_id")
        if op in ("add", "edit"):
            continue
        sub.add_argument(
            "--task", dest="task_id", required=op in ("status", "disconnect")
        )
        if op == "exec":
            src = sub.add_mutually_exclusive_group(required=True)
            src.add_argument("command", nargs="?")
            src.add_argument("--query", choices=["hostname", "disk_usage"])
            src.add_argument("--script", type=Path)
            sub.add_argument("--sudo", action="store_true")
            sub.add_argument("--timeout", type=int, default=300)
    return cli


def dispatch(args):
    if args.op in ("add", "edit"):
        from .registration import register

        register(
            args.machine,
            edit=args.op == "edit",
        )
        return {"status": "completed", "machine": args.machine}
    data = vars(args).copy()
    if data.get("script"):
        data["script"] = data["script"].read_text(encoding="utf-8-sig")
    return invoke(**data)


def emit(result):
    print(json.dumps(result, ensure_ascii=False))
    if result.get("status") == "outcome_unknown":
        return 124
    if result.get("status") in ("failed", "denied", "expired", "cancelled", "error"):
        return 125
    return result.get("exit_code") or 0


def main():
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    try:
        return emit(dispatch(parser().parse_args()))
    except (KeyboardInterrupt, EOFError):
        return emit({"status": "cancelled"})
    except (ValueError, OSError, RuntimeError) as exc:
        return emit(
            {
                "status": "failed",
                "error": type(exc).__name__,
                "message": "请检查机器登记、可信主机文件及本地服务状态",
            }
        )


if __name__ == "__main__":
    sys.exit(main())
