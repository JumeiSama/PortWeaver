#!/usr/bin/env python3
"""检查可部署的静态站点，防止项目子路径、链接和搜索元数据在发布时失效。

只使用 Python 标准库，既能在本机运行，也能直接用于 GitHub Actions。
不请求外部链接：第三方服务暂时不可达不应该阻塞本地内容检查。
"""

import json
from html.parser import HTMLParser
from pathlib import Path
import sys
from urllib.parse import unquote, urljoin, urlsplit
import xml.etree.ElementTree as ET

BASE = "https://jumeisama.github.io/PortWeaver/"
ROOT = Path(__file__).resolve().parents[1] / "site"


class Page(HTMLParser):
    """保留页面的真实链接、锚点和结构化数据，不依赖浏览器执行脚本。"""

    def __init__(self, source):
        super().__init__(convert_charrefs=True)
        self.ids = set()
        self.references = []
        self.links = []
        self.meta = {}
        self.title = ""
        self.h1_count = 0
        self.lang = ""
        self.structured = []
        self.capture = None
        self.buffer = []
        self.feed(source)
        self.close()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if attrs.get("id"):
            self.ids.add(attrs["id"])
        if tag == "html":
            self.lang = attrs.get("lang", "")
        if tag == "h1":
            self.h1_count += 1
        if tag == "meta":
            self.meta[attrs.get("name", attrs.get("property", ""))] = attrs.get("content", "")
        if tag == "link":
            self.links.append(attrs)
        # 同时覆盖懒加载图片、视频封面和视频文件，避免文字页面正常但演示丢失。
        for key in ("href", "src", "poster"):
            if attrs.get(key):
                self.references.append(attrs[key])
        if tag == "title" or (tag == "script" and attrs.get("type") == "application/ld+json"):
            self.capture = tag
            self.buffer = []

    def handle_data(self, data):
        if self.capture:
            self.buffer.append(data)

    def handle_endtag(self, tag):
        if tag != self.capture:
            return
        value = "".join(self.buffer).strip()
        if tag == "title":
            self.title = value
        else:
            self.structured.append(json.loads(value))
        self.capture = None


def local_file(url):
    """将公开 URL 映射到 site/，显式检查 /PortWeaver/ 前缀以防子路径部署错误。"""
    parsed = urlsplit(url)
    if parsed.netloc != urlsplit(BASE).netloc:
        return None
    prefix = urlsplit(BASE).path
    if not parsed.path.startswith(prefix):
        raise ValueError(f"同域链接遗漏项目路径：{url}")
    relative = unquote(parsed.path[len(prefix):])
    target = (ROOT / relative).resolve()
    if ROOT.resolve() not in (target, *target.parents):
        raise ValueError(f"链接越过站点目录：{url}")
    if parsed.path.endswith("/"):
        target /= "index.html"
    return target


def main():
    errors = []
    pages = {}
    titles = set()
    descriptions = set()
    for file in sorted(ROOT.rglob("*.html")):
        relative = file.relative_to(ROOT).as_posix()
        url = BASE + relative.removesuffix("index.html")
        try:
            page = Page(file.read_text(encoding="utf-8"))
        except (ValueError, json.JSONDecodeError) as exc:
            errors.append(f"{relative}: HTML/JSON 解析失败：{exc}")
            continue
        pages[url] = page
        if not page.title or page.title in titles:
            errors.append(f"{relative}: 标题缺失或重复")
        titles.add(page.title)
        description = page.meta.get("description", "")
        if not description or description in descriptions:
            errors.append(f"{relative}: 页面简介缺失或重复")
        descriptions.add(description)
        if page.lang not in ("zh-CN", "en") or page.h1_count != 1:
            errors.append(f"{relative}: 需要明确语言和唯一主标题")
        canonical = [link.get("href") for link in page.links if link.get("rel") == "canonical"]
        if canonical != [url]:
            errors.append(f"{relative}: canonical 应指向自身公开地址")
        if page.meta.get("og:url") != url:
            errors.append(f"{relative}: 分享地址与页面地址不一致")
        if not page.meta.get("og:image") or page.meta.get("twitter:card") != "summary_large_image":
            errors.append(f"{relative}: 分享预览配置不完整")
        if not any(data.get("url") == url for data in page.structured):
            errors.append(f"{relative}: 结构化数据缺少页面地址")
        if "noindex" in page.meta.get("robots", "").lower():
            errors.append(f"{relative}: 公开页面被禁止索引")

    # 链接目标先全部解析后再验证锚点，避免文件遍历顺序导致误报。
    for url, page in pages.items():
        references = page.references + [page.meta.get("og:image", ""), page.meta.get("twitter:image", "")]
        for reference in filter(None, references):
            target_url = urljoin(url, reference)
            try:
                target = local_file(target_url)
                if target is None:
                    continue
                if not target.is_file():
                    errors.append(f"{url}: 本地资源不存在：{reference}")
                    continue
                parsed = urlsplit(target_url)
                if parsed.fragment and target.suffix == ".html":
                    target_page = pages.get(target_url.split("#", 1)[0]) or Page(target.read_text(encoding="utf-8"))
                    if unquote(parsed.fragment) not in target_page.ids:
                        errors.append(f"{url}: 锚点不存在：{reference}")
            except ValueError as exc:
                errors.append(str(exc))

    expected_alternates = {"zh-CN": BASE, "en": BASE + "en/", "x-default": BASE}
    for url in (BASE, BASE + "en/"):
        page = pages.get(url)
        actual = {link.get("hreflang"): link.get("href") for link in page.links if link.get("rel") == "alternate"} if page else {}
        if actual != expected_alternates:
            errors.append(f"{url}: 中英文互链不完整")
    tree = ET.parse(ROOT / "sitemap.xml")
    urls = [el.text for el in tree.findall("{*}url/{*}loc")]
    if set(urls) != set(pages) or len(urls) != len(set(urls)):
        errors.append("sitemap 必须恰好列出所有公开 HTML 页面的规范地址")
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print(f"PASS: {len(pages)} 个静态页面，元数据、中英文互链、全部本地资源与站点地图有效。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
