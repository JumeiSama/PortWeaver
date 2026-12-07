# Bundled components

PortWeaver is maintained at https://github.com/JumeiSama/PortWeaver and is derived from shao-ye/MultiPortProxy
(https://github.com/shao-ye/MultiPortProxy). The original MIT license and copyright
are preserved in LICENSE. The new PortWeaver branding and application changes
are also provided under MIT. This distribution is distinct from upstream releases.

These builds
also distribute two unmodified, independent executable programs:

| Component | Version | License | Corresponding source |
| --- | --- | --- | --- |
| mihomo | v1.19.34 | GPL-3.0 | https://github.com/MetaCubeX/mihomo/tree/v1.19.34 |
| Xray-core | v26.11.9 | MPL-2.0 | https://github.com/XTLS/Xray-core/tree/v26.11.9 |

License texts are included in `licenses/` in the release archive and embedded in
the application. Source archives for these exact versions accompany release
archives under `sources/`; retain those archives when redistributing the bundle.
The build script pins and checks SHA-256 digests in `scripts/cores.lock.json`.
These upstream components retain their original copyright and license terms.

Subscription YAML parsing links `go.yaml.in/yaml/v3` v3.0.4
(https://github.com/yaml/go-yaml), licensed under MIT and Apache-2.0 as described
in its bundled license. Its license and copyright notice are included as
`licenses/go-yaml-v3-LICENSE.txt` and `licenses/go-yaml-v3-NOTICE.txt`.
