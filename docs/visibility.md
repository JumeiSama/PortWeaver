# 项目曝光与收录维护

## 已有入口

- 中文主页：<https://jumeisama.github.io/PortWeaver/>
- 英文主页：<https://jumeisama.github.io/PortWeaver/en/>
- 场景教程：<https://jumeisama.github.io/PortWeaver/guides/>
- 站点地图：<https://jumeisama.github.io/PortWeaver/sitemap.xml>
- 推广素材与中英文介绍：[media-kit.md](media-kit.md)。

优先围绕实际功能介绍「多端口代理」「Mac 多端口代理」「Clash 多节点同时使用」。提到 MultiPortProxy 时明确衍生关系，不将 PortWeaver 表述为上游官方版本。不要购买 Stars、堆砌关键词或批量发布无关链接。

## GitHub 与网站的维护方式

仓库 About 简介与 Topics 由 GitHub 保存，不在 README 文件内。README 首段应自然说明项目名称、用途、平台和来源；详细教程放在独立页面，首页保持简短。

`site/` 是直接部署的静态网页，中文和英文内容各有稳定地址，不依赖 JavaScript 切换。修改页面后运行：

```bash
python3 scripts/check_site.py
```

新增页面时，同时补充独特的标题、简介、指向自身的 canonical、页面内入口和 `site/sitemap.xml`。中英主页的 `hreflang` 互相指向对应翻译；未翻译的教程不伪造英文对应页。分享卡片为 `site/assets/social-preview.png`，操作示意为 `site/assets/walkthrough.webm`。

推送网站相关修改到 `main` 后，`Publish Website` 工作流检查页面并发布到 GitHub Pages，然后用 IndexNow 发送更新通知。密钥保存在仓库的 `INDEXNOW_KEY` Actions secret 中，验证文件只在部署时生成。通知失败不会撤回已经上线的网站，可查看最后一步日志并重跑工作流。

IndexNow 返回 200 表示请求已接收，202 表示已接收并等待验证；两者都不等于已经收录，更不代表获得排名。此流程不能代替 Google Search Console 验证与提交。

## Google：需要仓库维护者的个人账号验证

1. 登录 [Google Search Console](https://search.google.com/search-console/welcome)，添加 **URL 前缀** 资源：`https://jumeisama.github.io/PortWeaver/`。不要选择要求控制整个域名 DNS 的「网域」方式。
2. 选择「HTML 标记」，将平台给出的 `<meta name="google-site-verification" content="...">` 加到 `site/index.html` 的 `<head>` 中。部署完成后点击验证；验证标记应长期保留。
3. 在「站点地图」提交 `sitemap.xml`。
4. 在「网址检查」中检查主页和教程地址；平台提供「请求编入索引」时可以提交请求。
5. 随后查看网页索引状态与搜索效果。搜索引擎自行决定抓取、收录及排名，不承诺具体时间。

验证值是每个账号单独生成的，项目无法替维护者生成。无需提供 Google 密码、验证码或浏览器 Cookie。

## Bing 与其他站长工具

部署后的 IndexNow 通知可帮助支持该协议的搜索引擎发现页面。如果需要 Bing 搜索曝光、点击与收录报告，请登录 [Bing Webmaster Tools](https://www.bing.com/webmasters/)，添加同一站点并按其提示验证，或导入已经验证的 Google Search Console 站点，再提交站点地图。

GitHub 项目站点位于 `/PortWeaver/`。搜索引擎读取的是主机根目录 `/robots.txt`，不能把本项目下的 `/PortWeaver/robots.txt` 当作有效的主机抓取规则。本项目通过站内链接、站点地图提交与 IndexNow 通知发现页面；未创建误导性的项目目录 robots.txt。

## 看什么数据

```bash
python3 scripts/project_metrics.py --output .cache/visibility-latest.json
```

需要已登录、可访问仓库的 GitHub CLI；可通过 `GH_BIN` 指定它的路径。脚本只读取数据，不修改仓库或上传报告。默认输出目录在 `.gitignore` 内，不会把内部访问统计加入公开提交。

- GitHub：最近 14 天访问次数与独立访客、克隆次数、Stars、安装包下载次数。定期手动保存快照，避免把短期窗口当作历史总量。
- Google / Bing：已收录页面数、搜索词曝光、点击、点击率与平均位置。重点观察与产品功能相符的搜索词，而不是只盯宽泛词排名。
- 下载计数包含重复下载及维护者验证，不等于活跃用户。Stars 也不能换算成固定排名。

## 官方参考

- [GitHub 仓库搜索范围](https://docs.github.com/en/search-github/searching-on-github/searching-for-repositories)
- [GitHub Topics](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/classifying-your-repository-with-topics)
- [GitHub Pages 自定义工作流](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)
- [Google SEO 入门指南](https://developers.google.com/search/docs/fundamentals/seo-starter-guide)
- [Google 多语言站点](https://developers.google.com/search/docs/specialty/international/managing-multi-regional-sites)
- [Google 构建和提交站点地图](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)
- [IndexNow 协议](https://www.indexnow.org/documentation)
