#!/usr/bin/env python3
"""下载锁定版本并校验，再将可执行文件压缩为 Go embed 资源。仅构建时联网。"""
import argparse
import gzip
import hashlib
import io
import json
from pathlib import Path
import time
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parent.parent

def download(url):
    # 重试仅用于临时网络错误；摘要不匹配始终中止，不将未知文件打入发行包。
    for attempt in range(3):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": "PortWeaver-build"})
            with urllib.request.urlopen(req, timeout=180) as response:
                return response.read()
        except Exception:
            if attempt == 2:
                raise
            time.sleep(attempt + 1)

def prepare(target):
    entries = json.loads((ROOT / "scripts/cores.lock.json").read_text())[target]
    staging = ROOT / "cores"
    cache = ROOT / ".cache/cores"
    cache.mkdir(parents=True, exist_ok=True)
    manifest = {"target": target, "cores": []}
    # 先收集全部资源，成功后再发布清单，避免构建中途失败留下“看似完整”的清单。
    manifest_path = staging / "manifest.json"
    manifest_path.unlink(missing_ok=True)
    for entry in entries:
        archive = cache / entry["sha256"]
        if not archive.exists():
            print("Downloading", entry["url"], flush=True)
            archive.write_bytes(download(entry["url"]))
        data = archive.read_bytes()
        if hashlib.sha256(data).hexdigest() != entry["sha256"]:
            archive.unlink()
            raise ValueError("Archive checksum mismatch: " + entry["name"])
        if entry["url"].endswith(".gz"):
            binary = gzip.decompress(data)
        else:
            with zipfile.ZipFile(io.BytesIO(data)) as bundle:
                # 不展开任意压缩路径；仅选择对应的程序，防止路径穿越与多余 geodata 膨胀。
                names = [n for n in bundle.namelist() if Path(n).name.lower() in
                         (entry["name"], entry["name"] + ".exe") or
                         (entry["name"] == "mihomo" and Path(n).name.endswith(".exe"))]
                if len(names) != 1:
                    raise ValueError("Ambiguous executable in " + entry["url"])
                binary = bundle.read(names[0])
        (staging / (entry["name"] + ".gz")).write_bytes(gzip.compress(binary, mtime=0))
        license_cache = cache / (entry["name"] + "-" + entry["version"] + "-LICENSE")
        if not license_cache.exists():
            license_cache.write_bytes(download(entry["license"]))
        (staging / (entry["name"] + "-LICENSE.txt")).write_bytes(license_cache.read_bytes())
        manifest["cores"].append({"name": entry["name"], "version": entry["version"],
                                  "sha256": hashlib.sha256(binary).hexdigest()})
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n")
    print("Embedded cores ready:", target, flush=True)

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", required=True, choices=["darwin-arm64", "windows-amd64"])
    prepare(parser.parse_args().target)
