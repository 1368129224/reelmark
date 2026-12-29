#!/usr/bin/env python3
"""Generate an AltStore / SideStore / LiveContainer compatible source.json."""

from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
from pathlib import Path


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def build_source(
    repo: str,
    tag: str,
    version: str,
    build_version: str,
    ipa_path: Path,
    commit: str,
) -> dict:
    size = ipa_path.stat().st_size
    digest = sha256_file(ipa_path)
    now_iso = dt.datetime.now(dt.UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
    short_sha = commit[:7] if commit else "latest"

    download_url = f"https://github.com/{repo}/releases/download/{tag}/{ipa_path.name}"
    icon_url = (
        f"https://raw.githubusercontent.com/{repo}/main/"
        "ios/Reelmark/Assets.xcassets/AppIcon.appiconset/AppIcon.png"
    )
    website_url = f"https://github.com/{repo}"

    release_notes = (
        f"自动构建最新版本 v{version} (build {build_version}, commit {short_sha})。\n"
        f"未签名 IPA，适用于 LiveContainer 直接安装与更新。\n"
        f"SHA-256: {digest[:16]}..."
    )

    return {
        "name": "Reelmark iOS",
        "identifier": "com.reelmark.ios.source",
        "subtitle": "Reelmark 原生 iOS 客户端（未签名 / LiveContainer）",
        "description": "Reelmark 独立原生 iOS 审片与快速打分客户端，由 GitHub Actions 自动构建最新未签名 IPA。",
        "iconURL": icon_url,
        "website": website_url,
        "tintColor": "#3B82F6",
        "featuredApps": ["com.reelmark.ios"],
        "apps": [
            {
                "name": "Reelmark",
                "bundleIdentifier": "com.reelmark.ios",
                "developerName": "Reelmark",
                "subtitle": "独立 iOS 审片与快速打分客户端",
                "localizedDescription": (
                    "通过 /api/v1/* 与 Bearer Token 直连 Reelmark 后端，支持多源片库浏览、"
                    "关键字搜索与筛选、多选批量整理、全屏竖滑硬解播放与 1~5 星快速打分，以及完整服务端路径与配置管理。"
                ),
                "iconURL": icon_url,
                "tintColor": "#3B82F6",
                "category": "utilities",
                "version": version,
                "versionDate": now_iso,
                "versionDescription": release_notes,
                "downloadURL": download_url,
                "size": size,
                "versions": [
                    {
                        "version": version,
                        "buildVersion": build_version,
                        "date": now_iso,
                        "localizedDescription": release_notes,
                        "downloadURL": download_url,
                        "size": size,
                        "minOSVersion": "16.0",
                    }
                ],
                "appPermissions": {
                    "entitlements": [],
                    "privacy": {
                        "NSLocalNetworkUsageDescription": "Reelmark 需要访问局域网以连接您的私人视频库服务器。"
                    },
                },
            }
        ],
        "news": [],
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Generate LiveContainer / AltStore source.json")
    parser.add_argument("--repo", required=True, help="GitHub repository in owner/name format")
    parser.add_argument("--tag", default="ios-latest", help="GitHub release tag hosting the IPA")
    parser.add_argument("--version", required=True, help="Marketing version string, e.g. 0.1.3")
    parser.add_argument("--build", required=True, help="Build number string, e.g. 3")
    parser.add_argument("--ipa", required=True, type=Path, help="Path to the built unsigned IPA")
    parser.add_argument("--commit", default="", help="Git commit SHA")
    parser.add_argument("--output", required=True, type=Path, help="Output source.json path")
    args = parser.parse_args()

    payload = build_source(
        repo=args.repo,
        tag=args.tag,
        version=args.version,
        build_version=args.build,
        ipa_path=args.ipa,
        commit=args.commit,
    )
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"Generated {args.output} for v{args.version} (build {args.build}, {args.ipa.stat().st_size} bytes)")


if __name__ == "__main__":
    main()
