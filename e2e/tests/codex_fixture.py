#!/usr/bin/env python3
"""Synthetic Codex CLI 0.173.0 index-only protocol fixture."""
import json
import os
from pathlib import Path
import sys

scenario = os.environ["LUDEX_SCENARIO"]
if sys.argv[1:] == ["--version"]:
    if scenario == "version-error":
        sys.exit("private fixture error")
    print("codex-cli 0.173.0")
    sys.exit(0)

assert sys.argv[1:] == ["app-server", "--listen", "stdio://"]
home = Path(os.environ["CODEX_HOME"])
project = Path(os.environ.get("LUDEX_PROJECT", os.getcwd()))
is_report = scenario.startswith(("files", "tokens", "commands"))


def thread(id, created, updated, **extra):
    return dict(id=id, cwd=str(project), path=str(home / "sessions" / f"{id}.jsonl"),
                createdAt=created, updatedAt=updated, source="cli", parentThreadId=None,
                ephemeral=False, **extra)

for line in sys.stdin:
    request = json.loads(line)
    method = request["method"]
    if method == "initialized":
        continue
    if method == "initialize":
        if is_report:
            assert request["params"]["capabilities"]["experimentalApi"] is True
        result = {}
    else:
        assert method == "thread/list"
        params = request["params"]
        cursor = params.pop("cursor", None)
        ancestor = params.pop("ancestorThreadId", None)
        if ancestor is not None:
            assert is_report
            assert cursor is None and ancestor in ("0", "1")
            assert params == dict(useStateDbOnly=True, archived=False, sortKey="updated_at",
                                  sortDirection="desc", limit=100)
            child = thread("child", 1767268800, 1767268860)
            child.update(parentThreadId="0", source="exec")
            descendants = [child] if ancestor == "0" and scenario in ("files", "tokens", "commands") else []
            if ancestor == "0" and scenario == "commands":
                grandchild = thread("grandchild", 1767268800, 1767268850)
                grandchild.update(parentThreadId="child", source={"subAgent": "other"})
                descendants.append(grandchild)
            result = dict(data=descendants, nextCursor=None)
            print(json.dumps(dict(id=request["id"], result=result)), flush=True)
            continue
        if params["sourceKinds"] == ["exec", "appServer", "subAgent", "unknown"]:
            assert is_report and cursor is None
            result = dict(data=[dict(thread("script", 1767268800, 1767268921), source="exec")],
                          nextCursor=None)
            print(json.dumps(dict(id=request["id"], result=result)), flush=True)
            continue
        assert params == dict(useStateDbOnly=True, archived=False, sourceKinds=["cli", "vscode"],
                              sortKey="updated_at", sortDirection="desc", limit=100)
        if scenario == "malformed-frame":
            print("invalid JSON", flush=True)
            continue
        if scenario == "oversized-frame":
            print(" " * (8 << 20), flush=True)
            continue
        if scenario == "server-eof":
            sys.exit(0)
        if scenario == "history-error":
            print(json.dumps(dict(id=request["id"], error=dict(code=-1, message="private fixture error"))), flush=True)
            continue
        if scenario == "files-error":
            print(json.dumps(dict(id=request["id"], error=dict(code=-1, message="private fixture error"))), flush=True)
            continue
        if is_report:
            assert cursor is None
            result = dict(data=[
                dict(thread("0", 1767268800, 1767268920), source="vscode"),
                thread("1", 1767268801, 1767268800),
            ], nextCursor=None)
        elif cursor is None:
            result = dict(data=[], nextCursor="next")
        else:
            assert cursor == "next"
            count = {"ready": 2, "partial": 3, "unreadable": 1, "unknown-count": 1, "unresolved-scope": 1}.get(scenario, 0)
            rows = [dict(id=str(i), cwd=os.getcwd(), path=str(home / "sessions" / f"{i}.jsonl"),
                         updatedAt=100-i, source="cli", parentThreadId=None, ephemeral=False,
                         preview="private fixture prompt") for i in range(count)]
            if scenario == "unresolved-scope":
                rows[0]["cwd"] = str(home / "deleted-checkout")
            if scenario == "ready":
                rows.append(dict(rows[-1], id="custom", source={"custom": "fixture"}))
            result = dict(data=rows, nextCursor=None)
    print(json.dumps(dict(method="fixture/notification")), flush=True)
    response = json.dumps(dict(id=request["id"], result=result))
    if scenario == "ready":
        response = response.replace('"source": "cli"', r'"source": "\u0063li"')
    print(response, flush=True)
