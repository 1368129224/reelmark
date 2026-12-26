#!/usr/bin/env python3
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
"""Flatten an over-nested organise target into <target root>/<Tag>/<file>.

Older configurations stacked three directory layers (target path that already
contained a folder + a literal `subdir_template` + the extra sub-directory typed
in the workspace).  This script rewrites the existing tree to the expected
layout: one directory per category (Tag), files directly inside it.

It also rewrites the bookkeeping in SQLite so undo/history keep working:
`organize_item.dst_path`, `organize_item.target_root` and `media.organized_to`.

Usage:
  python3 scripts/flatten_target.py --dry-run
  python3 scripts/flatten_target.py --apply
  python3 scripts/flatten_target.py --rollback data/flatten-target-<ts>.json
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sqlite3
import sys
import time

NAME_TAG = re.compile(r"^\d+星-([^-]+)-")


def parse_tag(name: str) -> str:
    m = NAME_TAG.match(name)
    return m.group(1) if m else "未分类"


def safe_makedirs(path: str) -> None:
    try:
        os.makedirs(path, exist_ok=True)
    except OSError as exc:
        raise SystemExit(f"创建目录失败 {path}：{exc}") from exc


def safe_rename(src: str, dst: str) -> None:
    try:
        os.rename(src, dst)
    except OSError as exc:
        raise SystemExit(f"移动失败 {src} -> {dst}：{exc}") from exc


def safe_rmdir(path: str) -> bool:
    try:
        os.rmdir(path)
        return True
    except OSError as exc:  # 非空或已被删除，忽略
        print(f"跳过删除目录 {path}：{exc}", file=sys.stderr)
        return False


def safe_read_json(path: str) -> dict:
    try:
        with open(path, encoding="utf-8") as fh:
            return json.load(fh)
    except (OSError, ValueError) as exc:
        raise SystemExit(f"读取日志失败 {path}：{exc}") from exc


def safe_write_json(path: str, payload: dict) -> None:
    try:
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(payload, fh, ensure_ascii=False, indent=2)
    except OSError as exc:
        print(f"写日志失败 {path}：{exc}", file=sys.stderr)


def unique(dst: str, taken: set[str]) -> str:
    if dst not in taken and not os.path.exists(dst):
        return dst
    stem, ext = os.path.splitext(dst)
    for i in range(1, 1001):
        cand = f"{stem} ({i}){ext}"
        if cand not in taken and not os.path.exists(cand):
            return cand
    raise SystemExit(f"无法为 {dst} 生成不冲突的名字")


def build_plan(root: str, db: sqlite3.Connection, container_root: str) -> dict:
    cur = db.cursor()
    by_dst = {}
    for row in cur.execute(
        "SELECT oi.rowid, oi.batch_id, oi.media_id, oi.dst_path, m.org_tag, m.organized_to "
        "FROM organize_item oi JOIN media m ON m.id = oi.media_id WHERE oi.undone_at = 0"
    ):
        by_dst[row[3]] = {"rowid": row[0], "batch_id": row[1], "media_id": row[2], "org_tag": row[4], "organized_to": row[5]}

    moves, db_only = [], []
    taken: set[str] = set()
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if not d.startswith(".")]
        for fn in sorted(filenames):
            if fn.startswith("."):
                continue
            abs_old = os.path.join(dirpath, fn)
            rel_old = os.path.relpath(abs_old, root)
            container_old = f"{container_root}/{rel_old.replace(os.sep, '/')}"
            row = by_dst.get(container_old)
            tag = (row or {}).get("org_tag") or ""
            tag = tag.strip() or parse_tag(fn)
            new_abs = unique(os.path.join(root, tag, fn), taken)
            taken.add(new_abs)
            rel_new = os.path.relpath(new_abs, root).replace(os.sep, "/")
            if rel_new == rel_old.replace(os.sep, "/"):
                continue
            moves.append({
                "old_rel": rel_old.replace(os.sep, "/"),
                "new_rel": rel_new,
                "old_abs": abs_old,
                "new_abs": new_abs,
                "tag": tag,
                "rowid": (row or {}).get("rowid"),
                "media_id": (row or {}).get("media_id"),
                "organized_to": (row or {}).get("organized_to", ""),
            })

    # Bookkeeping rows whose file no longer exists on disk: keep them consistent with the new root.
    seen = {m["rowid"] for m in moves if m["rowid"] is not None}
    for dst, row in by_dst.items():
        if row["rowid"] in seen:
            continue
        if not dst.startswith(container_root + "/"):
            continue
        rel_old = dst[len(container_root) + 1 :]
        if os.path.exists(os.path.join(root, rel_old)):
            continue
        tag = (row["org_tag"] or "").strip() or parse_tag(os.path.basename(rel_old))
        rel_new = f"{tag}/{os.path.basename(rel_old)}"
        db_only.append({"rowid": row["rowid"], "media_id": row["media_id"], "old_rel": rel_old,
                        "new_rel": rel_new, "organized_to": row["organized_to"]})
    return {"moves": moves, "db_only": db_only}


def apply_plan(root: str, db: sqlite3.Connection, container_root: str, plan: dict, log_path: str) -> None:
    cur = db.cursor()
    for m in plan["moves"]:
        safe_makedirs(os.path.dirname(m["new_abs"]))
        safe_rename(m["old_abs"], m["new_abs"])
        if m["rowid"] is not None:
            cur.execute(
                "UPDATE organize_item SET dst_path=?, target_root=? WHERE rowid=?",
                (f"{container_root}/{m['new_rel']}", container_root, m["rowid"]),
            )
        if m["media_id"] is not None:
            mode = (m["organized_to"] or "move:").split(":", 1)[0] or "move"
            cur.execute(
                "UPDATE media SET organized_to=? WHERE id=?",
                (f"{mode}:{m['new_rel']}", m["media_id"]),
            )
    for d in plan["db_only"]:
        cur.execute(
            "UPDATE organize_item SET dst_path=?, target_root=? WHERE rowid=?",
            (f"{container_root}/{d['new_rel']}", container_root, d["rowid"]),
        )
        if d["media_id"] is not None:
            mode = (d["organized_to"] or "move:").split(":", 1)[0] or "move"
            cur.execute("UPDATE media SET organized_to=? WHERE id=?", (f"{mode}:{d['new_rel']}", d["media_id"]))
    db.commit()

    # Remove directories that became empty (never the root itself).
    all_dirs = [dp for dp, _subdirs, _files in os.walk(root)]
    for dirpath in sorted(all_dirs, key=len, reverse=True):
        if dirpath == root:
            continue
        try:
            empty = not os.listdir(dirpath)
        except OSError:
            continue
        if empty:
            safe_rmdir(dirpath)

    safe_write_json(log_path, {"root": root, "container_root": container_root,
                               "created_at": int(time.time()), "moves": plan["moves"],
                               "db_only": plan["db_only"]})
    print(f"回滚日志：{log_path}")


def rollback(root: str, db: sqlite3.Connection, log_path: str) -> None:
    log = safe_read_json(log_path)
    cur = db.cursor()
    for m in reversed(log["moves"]):
        if os.path.exists(m["new_abs"]):
            safe_makedirs(os.path.dirname(m["old_abs"]))
            safe_rename(m["new_abs"], m["old_abs"])
        if m.get("rowid") is not None:
            cur.execute("UPDATE organize_item SET dst_path=?, target_root=? WHERE rowid=?",
                        (f"{log['container_root']}/{m['old_rel']}", log["container_root"], m["rowid"]))
        if m.get("media_id") is not None and m.get("organized_to"):
            cur.execute("UPDATE media SET organized_to=? WHERE id=?", (m["organized_to"], m["media_id"]))
    db.commit()
    print("已回滚文件与数据库记录")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default="/mnt/zero/nsfw/download/tgshelf-organized")
    ap.add_argument("--container-root", default="/media/target1")
    ap.add_argument("--db", default=os.path.join(os.path.dirname(__file__), "..", "data", "reelmark.db"))
    ap.add_argument("--apply", action="store_true")
    ap.add_argument("--rollback")
    args = ap.parse_args()

    db = sqlite3.connect(args.db)
    db.row_factory = sqlite3.Row
    if args.rollback:
        rollback(args.root, db, args.rollback)
        return

    plan = build_plan(args.root, db, args.container_root)
    print(f"待移动文件：{len(plan['moves'])}，仅数据库记录需更新：{len(plan['db_only'])}")
    for m in plan["moves"][:15]:
        print(f"  {m['old_rel']}  ->  {m['new_rel']}")
    if len(plan["moves"]) > 15:
        print(f"  … 其余 {len(plan['moves']) - 15} 个")
    for d in plan["db_only"]:
        print(f"  [仅DB] {d['old_rel']}  ->  {d['new_rel']}")
    if not args.apply:
        print("（dry-run，未改动任何文件；加 --apply 执行）")
        return
    log = os.path.join(os.path.dirname(os.path.abspath(args.db)), f"flatten-target-{int(time.time())}.json")
    apply_plan(args.root, db, args.container_root, plan, log)
    print("完成")


if __name__ == "__main__":
    sys.exit(main())
