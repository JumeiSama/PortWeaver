#!/usr/bin/env python3
"""生成项目曝光基线；只读取 GitHub 汇总数据，不上传或自动定时运行。

下载数只合计 DMG/ZIP，排除校验文件；下载次数并不等于独立安装用户数。
访问和克隆接口受仓库权限限制，缺失时明确标记，而不是填零掩盖问题。
"""

import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import subprocess
import sys

REPO = "JumeiSama/PortWeaver"


def github(endpoint, paginate=False):
    command = [os.environ.get("GH_BIN", "gh"), "api", f"repos/{REPO}/{endpoint}".rstrip("/")]
    if paginate:
        command += ["--paginate", "--slurp"]
    result = subprocess.run(command, capture_output=True, text=True, check=False)
    if result.returncode:
        # 不打印认证配置或完整环境；只让调用者知道哪个只读接口失败。
        raise RuntimeError(f"GitHub 接口不可用：{endpoint or 'repository'}")
    value = json.loads(result.stdout)
    return [item for page in value for item in page] if paginate else value


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, help="保存 JSON 的路径；省略时打印到终端")
    args = parser.parse_args()
    repo = github("")
    releases = github("releases?per_page=100", paginate=True)
    assets = [
        {"version": release["tag_name"], "file": asset["name"], "downloads": asset["download_count"]}
        for release in releases for asset in release["assets"]
        if not release.get("draft") and asset["name"].endswith((".zip", ".dmg"))
    ]
    report = {
        "capturedAtUTC": datetime.now(timezone.utc).isoformat(),
        "repository": REPO,
        "stars": repo["stargazers_count"],
        "forks": repo["forks_count"],
        "packageDownloads": sum(asset["downloads"] for asset in assets),
        "packages": assets,
        "notes": ["下载次数不等于独立用户数，可能包含维护者验证下载。", "搜索曝光和查询排名需在站长工具中查看。"],
    }
    for name in ("views", "clones"):
        try:
            value = github(f"traffic/{name}")
            report[f"{name}Last14Days"] = {"count": value["count"], "uniques": value["uniques"], "daily": value[name]}
        except RuntimeError as exc:
            report[f"{name}Last14Days"] = {"unavailable": str(exc)}
    result = json.dumps(report, ensure_ascii=False, indent=2) + "\n"
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(result, encoding="utf-8")
        print(f"已保存曝光基线：{args.output}")
    else:
        print(result, end="")


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, FileNotFoundError, json.JSONDecodeError) as exc:
        print(f"无法生成报告：{exc}", file=sys.stderr)
        sys.exit(1)
