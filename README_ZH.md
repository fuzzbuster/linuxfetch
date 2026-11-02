# LinuxFetch

仿照 [CrystalFetch](https://github.com/Distributive-Network/CrystalFetch) 制作的 **Linux 发行版 ISO 下载器**，使用 [mygo](https://github.com/egoist/mygo)（Go 原生 GUI 框架，macOS / Windows / Linux）编写。

左侧选择发行版 → 选择**镜像源 / 版本 / 架构** → 查看可下载映像列表 → 一键下载，支持**暂停 / 续传 / 取消**，并在下载完成后自动做 **SHA-256 校验**。镜像源采用**组合 URL** 方案预置了 MirrorZ 所列的国内镜像站，无需动态拉取镜像列表；每个发行版还内置**参考版本**作为网络不可用时的离线兜底。

English version: [README.md](README.md)。

## 功能

- **10 个发行版**：Ubuntu / Debian / Fedora / Arch Linux / openSUSE / Linux Mint / Kali Linux / Rocky Linux / AlmaLinux / CentOS Stream
- **多镜像源**：每个发行版只列出真正承载它的镜像站（清华 TUNA / 阿里云 / 中科大 USTC / 华为云 / 腾讯云 / 火山引擎），官方源恒为第一项；组合 URL 方案把「镜像站根 + 发行版路径」拼接成下载地址，无列表接口依赖
- **设置页**：切换界面语言（中文 / English）、为每个发行版设置默认镜像源、启用/停用镜像站、添加自定义镜像（名称 + 根地址 + 路径模板），全部持久化到 `~/.config/linuxfetch/config.json`
- **i18n 中英双语**：全部界面文案支持简体中文与英文，openSUSE 滚动版本地化为「Tumbleweed（滚动版）」/ "Tumbleweed (rolling)"
- **JSON 配置**：发行版地址（官方源、镜像路径、参考版本）统一放在 `distros.json`，通过 `go:embed` 嵌入后 `json.Unmarshal` 加载——参考版本更新脚本重写 JSON，不再改动 Go 代码
- **参考版本（离线兜底）**：官方版本列表获取失败（断网 / 站点改版）时自动切换为内置的每发行版参考版本，并标注「参考版本」
- 发行版 → 版本 → 架构 → 映像 四级选择流程，版本与架构下拉框自动刷新
- 映像列表展示文件名、类型、大小与 SHA-256 摘要，来自所选源（官方或镜像）的校验和
- 下载引擎
  - HTTP Range 断点续传（`.part` 文件），意外退出后可从断点继续
  - 实时进度、指数平滑速度、剩余时间（ETA）
  - 暂停 / 恢复 / 取消
  - 下载完成自动校验 SHA-256（来源校验和），结果醒目提示
  - 可随时更改保存目录，完成后在访达中显示
- 深色 / 浅色主题跟随系统
- 异步加载带防乱序令牌：快速切换发行版 / 版本不会出现旧结果覆盖新选择

## 镜像源支持

镜像站与发行版路径均为**预置配置**（`mirrors.go` + `distros.json` 的 `mirrorPaths`），下载地址 = `站点根 + 发行版路径 + 版本/架构子路径`；未配置该站的发行版自动不显示该镜像。仅 1 家镜像的发行版也自然支持（Mint 由阿里云、清华 TUNA、中科大 USTC 共同承载）。设置页添加的自定义镜像会复制所选内置站的路径表（`template` 字段），所以目录布局一致的自建镜像站无需逐发行版配置路径。

| 站点 | 根地址 | Ubuntu | Debian | Fedora | Arch | openSUSE | Mint | Kali | Rocky | Alma | CentOS |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 清华 TUNA | mirrors.tuna.tsinghua.edu.cn | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | linuxmint-cd/stable | kali-images | — | — | centos-stream |
| 阿里云 | mirrors.aliyun.com | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | linuxmint/stable | kali-images | rockylinux | almalinux | centos-stream |
| 中科大 USTC | mirrors.ustc.edu.cn | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | linuxmint-cd/stable | kali-images | rocky | — | — |
| 华为云 | mirrors.huaweicloud.com | ubuntu-releases | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | — | kali-images | rocky | almalinux | centos-stream |
| 腾讯云 | mirrors.cloud.tencent.com | — | debian-cd | fedora/releases | archlinux/iso | opensuse/distribution/leap | — | kali-images | rocky | almalinux | centos-stream |
| 火山引擎 | mirrors.volces.com | ubuntu-releases | debian | fedora/linux/releases | — | opensuse/distribution/leap | — | — | — | almalinux | centos-stream |

> 注：USTC 的 centos-stream 目录结构不稳定、腾讯云 ubuntu-releases 404、火山引擎无 Arch / Kali / Rocky 的 ISO 镜像（其 `kali/` 目录是 apt 软件包镜像而非 ISO），故这些组合不在表中（对应发行版的下拉里自然不出现该站）。华为云 `rocky/` 为 JS 渲染门户（无静态版本链接），故也不入 Rocky 行。阿里云于 2026-10-31 将 ubuntu-releases、linuxmint/stable、rockylinux、almalinux 等根路径改为门户页，解析器已适配；但 Rocky / Alma 的版本子页当前为 JS 空壳（`isos/x86_64` 404），待阿里迁移完成。全部抓取、大小探测与下载统一使用非浏览器 UA（`LinuxFetch/1.0`）：浏览器样式 UA 会让清华/中科大的 WAF 返回 403 或 JS 验证页（"Verifying - USTC Mirrors"），而该普通 UA 被所有已配源正常放行（2026-10-31 云主机实测，USTC ISO 返回真实文件，如 564 MB / 10.2 GB）。

镜像上的版本 / 映像目录与官方源同构，解析逻辑复用：Fedora 镜像按 `releases/<版本>/<变体>/<架构>/iso/` 目录枚举（官方 JSON 仅在官方源使用）；Arch 镜像按 `iso/<日期>/` 目录 + `sha256sums.txt` 枚举（含 `latest` 快捷目录）；openSUSE Tumbleweed 从所选镜像的 Leap 根推导出 Tumbleweed 根，Leap 与 Tumbleweed 均用官方稳定文件名。

## 参考版本（离线兜底）

每个发行版内置一份**参考版本列表**（来自各官方源的当前稳定版本），当在线版本列表获取失败或站点改版无版本目录时自动使用，并在界面标注「参考版本」：

`scripts/update_references.py` 优先读取 USTC、TUNA 提供的通用 MirrorZ / `isoinfo.json` ISO 索引。数据源地址、各发行版的文件名匹配规则、版本保留数量和别名统一配置在 `distros.json` 的 `referenceSources` / `referenceUpdate` 中。索引未覆盖的发行版使用官方 JSON API 或经 ISO 内容验证的目录补充；部分索引会保留已有参考版本，避免镜像同步滞后导致版本丢失或回退，获取失败则保留该发行版的原列表。脚本只写入发生变化的参考版本数组，保留文件其他内容的排版。

```sh
python3 scripts/update_references.py --dry-run  # 预览在线更新结果，不写入文件
python3 scripts/update_references.py            # 刷新内置参考数据
python3 -B -m unittest discover -s scripts -p 'test_*.py'
```

| 发行版 | 参考版本 |
| --- | --- |
| Ubuntu | 26.10 · 26.04.1 · 24.04.5 · 22.04.5 |
| Debian | current · 13.7.0 |
| Fedora | 44 · 43 · 42 |
| Arch Linux | 2026.10.01 · 2026.09.01 · latest（latest 仅镜像可用） |
| openSUSE | Tumbleweed（滚动版） · 15.6 · 15.5 |
| Linux Mint | 22.3 · 22.2 · 22.1 |
| Kali Linux | kali-2026.3 · kali-2026.2 |
| Rocky Linux | 10.2 · 9.8 · 8.10 |
| AlmaLinux | 10.2 · 9.8 · 8.10 |
| CentOS Stream | 10 · 9 |

## 支持矩阵

| 发行版 | 官方源 | 版本发现 | 校验和 | 说明 |
| --- | --- | --- | --- | --- |
| Ubuntu | releases.ubuntu.com | 目录列表 + SHA256SUMS | `hash [*]file` | 桌面 / 服务器（Live）ISO |
| Debian | cdimage.debian.org | 版本/架构目录 | SHA256SUMS | netinst / DVD-N |
| Fedora | getfedora.org/releases.json | 官方 JSON | 内嵌 sha256 | 全部变体 |
| Arch Linux | archlinux.org/releng | 官方 JSON | 内嵌 sha256 | 每月滚动 ISO |
| openSUSE | download.opensuse.org | 版本目录 / 稳定文件名 | SHA256SUMS | Tumbleweed / Leap |
| Linux Mint | mirrors.edge.kernel.org | 版本目录 + sha256sum.txt | `hash  file` | Cinnamon / Xfce / MATE |
| Kali Linux | cdimage.kali.org | 版本目录 + SHA256SUMS | `hash [*]file` | 默认 / 精简 / 网络安装 |
| Rocky Linux | download.rockylinux.org | 版本/架构目录 | `SHA256 (f) = h` | DVD / Minimal / Boot |
| AlmaLinux | repo.almalinux.org | 版本/架构目录 | `SHA256 (f) = h` | DVD / Minimal / Boot |
| CentOS Stream | mirror.stream.centos.org | 版本/架构目录 | `SHA256 (f) = h` | Boot / DVD / Minimal |

## 构建与运行

前置：Go 1.27+（mygo v0.7.3 要求），macOS 打包额外需要系统签名工具。

```sh
# 开发运行
go run .

# 全部单元测试（含下载引擎：续传、校验、取消；镜像表与参考版本）
go test .

# 联网实测（需要网络）
go test -tags live -v .
#   TestLiveAllDistros     每个发行版官方源（Kali/CentOS 官方源可能被网络风控 403/RST）
#   TestLiveMirrors        每个发行版至少一个镜像可用（严格门禁）
#   TestLiveMirrorMatrix   发行版 × 镜像全组合探测（失败仅记录，覆盖报告）
#   TestLiveReferenceVersions  参考版本逐一验证

# 打包 macOS 应用（.app + dmg）
go run github.com/egoist/mygo/cmd/mygo@v0.7.3 build -o build .
# 产物：build/darwin-arm64/LinuxFetch.app 与 linuxfetch-0.1.0-arm64.dmg
```

发布 tag（`v*`）由 `.github/workflows/release.yml` 自动打包；镜像 / 参考版本的新鲜度由 `.github/workflows/update-references.yml` 维护（每周定时 + 手动触发）。

## 项目结构

```
main.go          入口：创建 1040×720 窗口，加载视图
app.go           App 状态机：页面路由、异步加载发行版/版本/映像、下载动作、目录选择
view.go          声明式主视图：侧边栏、镜像源/版本/架构选择器、映像列表、下载面板、状态栏
settings.go      设置页：界面语言、每发行版默认镜像源、镜像站开关、添加/删除自定义镜像
config.go        用户配置（config.json）：加载 / 保存 / 应用（语言、停用与自定义镜像、默认镜像）
i18n.go          中英文文案键表：T()/Tf()/Errf()、版本显示本地化
sources.go       共享 Image/Distro 类型 + 探测工具
ubuntu.go …      按发行版拆分（每发行版一个文件 + major_shared.go）
distros.go       由 distros.json 经 go:embed 构造发行版注册表
distros.json     JSON 配置：官方源、镜像路径、参考版本及更新规则
scripts/         参考版本更新器（通用 ISO 索引 + 官方源补充）及测试
mirrors.go       镜像站注册表：站点根 + 组合 URL 逻辑 + 镜像下拉选项
download.go      下载引擎（Range 续传 + SHA-256 校验 + 速度/ETA）
parse.go         HTML 列表解析（固定 layout）、校验和解析、版本排序、单位格式化
*_test.go        单元测试 / 下载引擎集成测试 / 官方源+镜像 live 测试 / UI 离屏渲染测试
mygo.json        mygo 打包配置
AGENTS.md        面向 AI 代理与贡献者的约定
```

## 设置与配置

侧边栏底部的「⚙ 设置」入口打开设置页：

- **界面语言**：中文 ⇄ English 一键切换，全界面即时本地化并持久化。
- **默认镜像源**：每个发行版一个下拉框，选定后打开该发行版时自动预选该镜像。
- **镜像源**：镜像站开关列表（官方源恒开启）；可「添加镜像源…」——填写名称、根地址（http/https）并从内置站选择路径模板，之后可随时删除。

所有设置持久化到 `~/.config/linuxfetch/config.json`（macOS 为 `~/Library/Application Support/linuxfetch/config.json`），下次启动自动生效。

## 界面预览

运行以下命令生成离屏预览（`ui.Tester`），包含浅色、深色及最小窗口布局：

```sh
go test -run 'TestRender(Previews|MinSizes)$' -count=1 -v .
```

测试日志会显示输出目录（系统临时目录中的 `linuxfetch-previews`）。生成的截图不纳入版本控制。

## 已知限制

- 官方源在网络受限环境可能被风控：Kali 官方源（cdimage.kali.org）曾多次连接重置、CentOS 官方源（mirror.stream.centos.org）偶发 403——均为服务端行为，非代码问题；对应发行版均有其它镜像可用，换网络或换镜像即可。清华与中科大的 WAF 只拦截**浏览器样式 UA**：因此全部抓取、大小探测与下载统一使用 `LinuxFetch/1.0`（下载层 UA），所有已配源均正常放行——USTC 甚至返回真实 ISO（云主机实测 564 MB / 10.2 GB）。手动 curl 若用浏览器 UA 打清华/中科大，会得到假阴性的 403 / JS 验证页。华为云 `rocky/` 为 JS 门户（无静态版本链接，超出 fixed-layout 解析契约）；阿里 Rocky / Alma 版本子页在其门户迁移期间为 JS 空壳——这些格由其它已配镜像兜底。
- openSUSE 官方根目录已改版为落地页（无版本链接），版本发现自动回退到参考版本（Tumbleweed + Leap 稳定版）；镜像上的 Leap 目录仍可直接枚举。
- openSUSE 的 MirrorCache 目录页为 JS 渲染，无法直接解析表格，Tumbleweed / Leap 使用官方稳定文件名构造下载链接；文件大小探测 HEAD 被部分重定向镜像拒绝时自动回退单字节 Range GET。
- 沙箱无 GUI 会话时无法截取真实窗口，界面验证采用 mygo 自带的离屏渲染（`ui.Tester`）完成。
