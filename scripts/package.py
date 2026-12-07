#!/usr/bin/env python3
"""生成 macOS 拖拽安装 DMG / .app ZIP 及 Windows 发行包，并附上校验与第三方源码。"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import plistlib
import re
import tempfile

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / 'scripts'))
from prepare_cores import prepare, download

def package(target, version):
    if not re.fullmatch(r'v?\d+\.\d+\.\d+(?:-[A-Za-z0-9.-]+)?', version):
        raise ValueError('Version must look like v1.1.0 or v1.1.0-local')
    prepare(target)
    output = ROOT / 'dist'
    output.mkdir(exist_ok=True)
    name = 'PortWeaver-' + version + '-' + target
    # 在系统临时目录完成签名和归档，避免 iCloud 等同步服务重新附加 Finder 元数据。
    # 临时目录会自动清理，dist 仅保留可分发的 ZIP、DMG 和对应摘要。
    with tempfile.TemporaryDirectory(prefix='mpp-package-') as workspace:
        stage = Path(workspace) / name
        stage.mkdir()
        build_package(target, version, stage, output / (name + '.zip'))

def build_package(target, version, stage, archive):
    env = dict(os.environ, GOOS=target.split('-')[0], GOARCH=target.split('-')[1])
    if target == 'darwin-arm64':
        if sys.platform != 'darwin':
            raise RuntimeError('Native macOS packaging requires macOS and Xcode command line tools')
        env['CGO_ENABLED'] = '1'
        env['MACOSX_DEPLOYMENT_TARGET'] = '13.0'
        env['CGO_CFLAGS'] = env.get('CGO_CFLAGS', '') + ' -mmacosx-version-min=13.0'
        env['CGO_LDFLAGS'] = env.get('CGO_LDFLAGS', '') + ' -mmacosx-version-min=13.0'
        bundle = stage / 'PortWeaver.app'
        macos = bundle / 'Contents/MacOS'
        resources = bundle / 'Contents/Resources'
        macos.mkdir(parents=True)
        resources.mkdir(parents=True)
        executable = macos / 'PortWeaver'
        info = {'CFBundleName':'PortWeaver', 'CFBundleDisplayName':'PortWeaver',
                'CFBundleIdentifier':'com.portweaver.desktop', 'CFBundleExecutable':'PortWeaver',
                'CFBundlePackageType':'APPL', 'CFBundleShortVersionString':version.lstrip('v').split('-')[0],
                'CFBundleVersion':'1', 'LSMinimumSystemVersion':'13.0',
                'NSHighResolutionCapable':True, 'CFBundleIconFile':'AppIcon',
                # 本机 UI 由 HTTP 提供；仅放行本地网络，保留系统对外部地址的默认策略。
                'NSAppTransportSecurity':{'NSAllowsLocalNetworking':True}}
        (bundle / 'Contents/Info.plist').write_bytes(plistlib.dumps(info))
        iconset = stage.parent / 'AppIcon.iconset'
        iconset.mkdir()
        # 从统一的新品牌图标生成所有尺寸，Finder、Dock 和网页保持一致。
        # sips 为 macOS 自带工具，打包无需额外安装绘图库。
        for size in (16,32,128,256,512):
            for scale in (1,2):
                filename = f'icon_{size}x{size}'+('@2x' if scale==2 else '')+'.png'
                subprocess.run(['sips','-z',str(size*scale),str(size*scale),str(ROOT/'web/favicon.png'),
                                '--out',str(iconset/filename)],check=True,stdout=subprocess.DEVNULL)
        subprocess.run(['iconutil','-c','icns',str(iconset),'-o',str(resources/'AppIcon.icns')],check=True)
        shutil.copy(ROOT/'web/status-icon.png', resources/'StatusIconTemplate.png')
        flags = '-buildid='
    else:
        env['CGO_ENABLED']='0'
        executable = stage / 'PortWeaver.exe'
        flags = '-H windowsgui -buildid='
    resource = ROOT/'resource_windows_amd64.syso'
    previous_resource = resource.read_bytes() if resource.exists() else None
    try:
        if target == 'windows-amd64':
            info = json.loads((ROOT/'versioninfo.json').read_text())
            parts = [int(p) for p in version.lstrip('v').split('-')[0].split('.')]+[0]
            file_version = dict(zip(('Major','Minor','Patch','Build'), parts))
            info['FixedFileInfo']['FileVersion'] = file_version
            info['FixedFileInfo']['ProductVersion'] = file_version
            info['StringFileInfo']['FileVersion'] = '.'.join(map(str,parts))
            info['StringFileInfo']['ProductVersion'] = '.'.join(map(str,parts))
            metadata = ROOT/'.cache/versioninfo.release.json'
            metadata.write_text(json.dumps(info,ensure_ascii=False,indent=2)+'\n')
            # 固定资源生成器版本，构建版本号来自同一个参数，避免图标或版本信息丢失。
            subprocess.run(['go','run','github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.7.0',
                            '-64','-o',str(resource),'-icon','app.ico',str(metadata)],cwd=ROOT,check=True)
        subprocess.run(['go','build','-trimpath','-ldflags',flags,'-o',str(executable),'.'],cwd=ROOT,env=env,check=True)
    finally:
        # 不把 Windows 专用资源留给下一次 macOS 构建，同时保留构建前的本地资源。
        if target == 'windows-amd64':
            if previous_resource is None:
                resource.unlink(missing_ok=True)
            else:
                resource.write_bytes(previous_resource)
    if target == 'darwin-arm64':
        # 某些同步目录会给新建 .app 附加 Finder 元数据，codesign 会拒绝这类内容。
        # 只清理本次生成包内的显示元数据，不修改源文件或系统安全设置。
        for attribute in ('com.apple.FinderInfo', 'com.apple.ResourceFork'):
            # macOS 的部分 Python 发行版没有 os.listxattr；使用系统自带工具保证兼容。
            # 未设置该属性时 xattr 会返回非零，最终以 codesign 的检查结果判定是否成功。
            subprocess.run(['xattr','-r','-d',attribute,str(bundle)],
                           stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        # 临时签名确保 Apple Silicon 可执行；正式公开发行仍可接入开发者证书与公证。
        subprocess.run(['codesign','--force','--deep','--sign','-',str(bundle)],check=True)
        subprocess.run(['codesign','--verify','--deep','--strict',str(bundle)],check=True)
    for name in ('README.md','LICENSE','THIRD_PARTY_NOTICES.md'):
        shutil.copy(ROOT/name,stage/name)
    shutil.copytree(ROOT/'docs',stage/'docs')
    licenses = stage/'licenses'
    licenses.mkdir()
    for path in (ROOT/'licenses').glob('*.txt'):
        shutil.copy(path,licenses/path.name)
    for path in (ROOT/'cores').glob('*-LICENSE.txt'):
        shutil.copy(path,licenses/path.name)
    # 对应版本的完整源码随归档分发，满足第三方内核的再分发要求。
    sources = stage/'sources'
    sources.mkdir()
    manifest = json.loads((ROOT/'cores/manifest.json').read_text())
    repositories = {'mihomo':'MetaCubeX/mihomo', 'xray':'XTLS/Xray-core'}
    # 直接读取本次嵌入的版本，升级锁文件后不会误带旧版源码。
    for entry in manifest['cores']:
        repo, tag = repositories[entry['name']], entry['version']
        name = repo.split('/')[1]+'-'+tag+'.tar.gz'
        cached = ROOT/'.cache/cores'/name
        if not cached.exists():
            print('Downloading corresponding source:',repo,tag,flush=True)
            cached.write_bytes(download('https://codeload.github.com/'+repo+'/tar.gz/refs/tags/'+tag))
        shutil.copy(cached,sources/name)
    (stage/'cores-manifest.json').write_bytes((ROOT/'cores/manifest.json').read_bytes())
    sums = []
    for path in sorted(stage.rglob('*')):
        if path.is_file():
            sums.append(hashlib.sha256(path.read_bytes()).hexdigest()+'  '+path.relative_to(stage).as_posix())
    (stage/'SHA256SUMS.txt').write_text('\n'.join(sums)+'\n')
    if target == 'darwin-arm64':
        # 不把宿主目录的资源叉或同步元数据带入归档；代码签名资源属于普通文件，会完整保留。
        subprocess.run(['ditto','-c','-k','--norsrc','--keepParent',str(stage),str(archive)],check=True)
    else:
        shutil.make_archive(str(archive.with_suffix('')),'zip',stage.parent,stage.name)
    archive.with_name(archive.name+'.sha256').write_text(hashlib.sha256(archive.read_bytes()).hexdigest()+'  '+archive.name+'\n')
    print(archive,flush=True)
    if target == 'darwin-arm64':
        build_macos_dmg(stage, archive.with_suffix('.dmg'))

def build_macos_dmg(stage, image):
    """复用已签名的应用生成拖拽安装镜像；许可证和对应源码随镜像一起交付。"""
    installer = stage.parent / 'installer'
    installer.mkdir()
    # copytree 保留执行权限；不能使用会丢失权限的普通 ZIP 提取流程来拼装 .app。
    shutil.copytree(stage/'PortWeaver.app', installer/'PortWeaver.app', symlinks=True)
    (installer/'Applications').symlink_to('/Applications')
    (installer/'安装说明.txt').write_text(
        'PortWeaver for macOS（Apple Silicon）\n\n'
        '安装：将 PortWeaver.app 拖入 Applications，然后从“应用程序”打开。\n'
        '系统要求：Apple Silicon（M 系列）、macOS 13 或更高版本。\n\n'
        'mihomo 与 Xray 已内置，无需额外下载或指定路径。\n'
        '支持 Clash / v2ray 订阅：打开“订阅管理”添加链接，在节点列表启用所需节点，再启动服务。'
        '多个订阅的节点可同时使用，每个启用节点具有独立本地端口。\n'
        '新版使用独立名称、图标和数据目录。首次运行会读取旧本地 MultiPortProxy 的节点及偏好，'
        '不修改旧文件；请手动启动服务，避免与原版争用端口。\n\n'
        '本地构建尚未经过 Apple Developer ID 签名及公证。首次打开若被系统阻止，'
        '请核对来源与 .dmg.sha256，再到“系统设置 → 隐私与安全性”允许打开。'
        '请勿关闭系统的整体安全保护。\n\n'
        '基于 shao-ye/MultiPortProxy 修改，与上游官方发行版区分。'
        '重新分发时请保留“开源许可与源码”文件夹。\n', encoding='utf-8')
    notices = installer/'开源许可与源码'
    notices.mkdir()
    for name in ('LICENSE','THIRD_PARTY_NOTICES.md','cores-manifest.json'):
        shutil.copy(stage/name, notices/name)
    for name in ('licenses','sources'):
        shutil.copytree(stage/name, notices/name)
    subprocess.run(['codesign','--verify','--deep','--strict',str(installer/'PortWeaver.app')],check=True)
    subprocess.run(['hdiutil','create','-ov','-format','UDZO','-imagekey','zlib-level=9',
                    '-volname','PortWeaver','-srcfolder',str(installer),str(image)],check=True)
    subprocess.run(['hdiutil','verify',str(image)],check=True)
    image.with_name(image.name+'.sha256').write_text(
        hashlib.sha256(image.read_bytes()).hexdigest()+'  '+image.name+'\n')
    print(image,flush=True)

if __name__ == '__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--target',required=True,choices=['darwin-arm64','windows-amd64'])
    p.add_argument('--version',default='v1.2.0-local')
    args=p.parse_args()
    package(args.target,args.version)
