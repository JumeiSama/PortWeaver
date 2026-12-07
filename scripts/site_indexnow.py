#!/usr/bin/env python3
"""为 Pages 生成 IndexNow 验证文件，并在部署成功后通知搜索引擎。

密钥仅来自 GitHub Actions secret；不把它写入源码、提交历史或日志。
keyLocation 明确指向 /PortWeaver/，因此无需取得整个 github.io 主机的根目录。
"""

import argparse
import json
import os
from pathlib import Path
import re
import sys
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
from urllib.request import Request, urlopen
import xml.etree.ElementTree as ET

BASE = "https://jumeisama.github.io/PortWeaver/"
ROOT = Path(__file__).resolve().parents[1] / "site"
ENDPOINT = "https://api.indexnow.org/indexnow"


def key_value():
    key = os.environ.get("INDEXNOW_KEY", "")
    if not re.fullmatch(r"[a-f0-9]{32,64}", key):
        raise ValueError("请配置包含 32–64 位小写十六进制字符的 INDEXNOW_KEY secret。")
    return key


def submit(key):
    key_url = BASE + "indexnow-" + key + ".txt"
    # Pages 的部署完成事件可能早于 CDN 更新；等待验证文件实际可读再提交。
    verified = False
    for attempt in range(6):
        try:
            with urlopen(key_url, timeout=15) as response:
                verified = response.read(256).decode("utf-8").strip() == key
            if verified:
                break
        except (HTTPError, URLError, TimeoutError, UnicodeError):
            pass
        if attempt < 5:
            time.sleep(10)
    if not verified:
        raise ValueError("Pages 验证文件尚未可读；稍后可重新运行站点工作流。")

    urls = [item.text for item in ET.parse(ROOT / "sitemap.xml").findall("{*}url/{*}loc")]
    if not urls or not all(url.startswith(BASE) for url in urls):
        raise ValueError("站点地图包含不属于本项目的地址，已停止提交。")
    payload = {"host": urlsplit(BASE).netloc, "key": key, "keyLocation": key_url, "urlList": urls}
    request = Request(ENDPOINT, data=json.dumps(payload).encode("utf-8"), method="POST", headers={"Content-Type": "application/json; charset=utf-8", "User-Agent": "PortWeaver-Pages/1.0"})
    with urlopen(request, timeout=30) as response:
        status = response.status
    if status not in (200, 202):
        raise ValueError(f"IndexNow 返回非预期状态：HTTP {status}")
    # 200/202 只代表请求已收到或验证中，不能报告为页面已经收录。
    message = f"IndexNow 已接收 {len(urls)} 个页面的通知（HTTP {status}）；不代表已经收录或获得排名。"
    print(message)
    if os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as summary:
            summary.write(message + "\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("prepare", "submit"))
    args = parser.parse_args()
    try:
        key = key_value()
        if args.action == "prepare":
            (ROOT / ("indexnow-" + key + ".txt")).write_text(key, encoding="utf-8")
            print("IndexNow 验证文件已加入部署目录。")
        else:
            submit(key)
    except HTTPError as exc:
        # 不回显异常 URL 或响应正文，避免把验证密钥带入日志。
        print(f"IndexNow 请求未完成（HTTP {exc.code}）。", file=sys.stderr)
        return 1
    except (ValueError, URLError, TimeoutError):
        print("IndexNow 未完成：请检查 secret、站点验证文件与网络，然后重试工作流。", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
