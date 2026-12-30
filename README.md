# 声屿 · 音乐下载器

按歌单 ID 批量保存音频、原文 LRC 歌词和封面。脚本会把歌名、歌手、封面和歌词写入 MP3 或 FLAC 标签，播放器可以直接从音频读取这些信息。

## 桌面客户端

在 [GitHub Releases](https://github.com/humandetail/music-downloader/releases/latest) 下载系统对应的 ZIP，解压后打开应用。如果旧版还在菜单栏运行，先用 ⌘Q 退出。桌面版在 Go 进程中搜索、下载和读取音乐，常规播放无需 Python 或本地 HTTP 端口。macOS 14 及以上的 Intel 机型选 x86_64，Apple Silicon 选 arm64。Windows 10/11 x64 解压后运行 `Shengyu.exe`，需要 Microsoft Edge WebView2 Runtime。Windows 版跟随系统默认音频输出，快捷键用 Ctrl 替代 ⌘。

- 正式版每 24 小时自动检查一次 GitHub Releases。在「设置 → 检查更新」可随时检查，包括已跳过的版本。选择「立即更新」后可后台下载，校验通过后自动退出、替换并重启。请将应用放在可写目录中。
- 首次从项目内启动会使用现有的 `music` 目录。在其他位置首次启动默认使用 `~/Music/声屿`。
- 在「本地曲库 → 切换曲库」选择包含 `songs`、`covers` 和 `lyrics` 的上层目录。新下载也会写到该目录，切换不会移动已有文件。搜索和下载结束或暂停下载后可切换。新目录读取失败时继续使用原曲库和队列。
- macOS 菜单栏默认显示实时歌词，无同步歌词时显示歌名。长句在播放时滚动。鼠标悬停可切歌或暂停，点击文字或图标展开歌曲信息和播放控制，右键打开原菜单。在「设置 → 菜单栏显示」可切换实时歌词、歌曲名或仅图标。仅图标模式点击后可控制播放。
- Windows 托盘菜单可以切歌、播放、暂停和重新打开窗口。关闭窗口后播放和下载继续运行。按 ⌘Q 或选「退出声屿」才结束进程。下载记录按曲库存入 SQLite。重新启动后，未完成任务以暂停状态恢复，点击「继续」重新连接。
- 播放时每隔约 2.5 秒保存一次进度。重新打开会恢复该曲库的播放队列、曲目、位置和音量，按播放继续。数据库位于 `~/Library/Application Support/app.shengyu.player/player.sqlite3`。
- 优先使用 MyGo 原生流式解码，无法打开的格式交给 WebKit。下载音质为请求档位，实际文件取决于音源。

### 个人稳定版

- v0.6.0 加强断点续传、切换曲库和播放状态保存。旧版数据库原地沿用。无法解析的播放进度、收藏歌单或偏好设置会保留在 SQLite 的 `settings` 表中，键名以 `recovery:` 开头。需要备份时，完全退出后复制 `player.sqlite3` 和音乐目录。
- v1.0.0 减少空闲扫描和播放轮询。声音面板关闭时停止频谱计算。无均衡器增益且未启用自动音量时，原生音频跳过音效处理。
- v1.1.0 提供十种均衡器预设，增加 3D 丽音和峰值压缩。K 歌支持本地生成伴奏、缓存及原唱切换，需单独安装模型。
- v1.2.0 新增 macOS 菜单栏歌词与播放控制。主界面、桌面歌词和菜单栏支持主题色、专辑色与流光渐变染色。
- v1.3.0 更新主窗口和迷你播放器，加入金属音量旋钮与实时频谱。首次请手动安装，后续可从「设置 → 检查更新」升级。
- v1.4.0 支持单独补下歌词、全库随机和插播、定时停止、歌词偏移、曲库记录备份、歌单交换、全局快捷键自定义和原采样率输出。
- v1.5.0 支持按歌单顺序补齐网易云歌曲信息，新增本地歌曲删除功能。
- 在主窗口按 ⌘F 定位曲库筛选，⌘K 定位在线搜索，⌘, 打开设置，Esc 收起当前面板。

### 搜索、下载与文件夹

- 在「在线搜索」选择自动、网易云直连或 GD 的网易云、酷我、JOOX。自动搜索先使用直连目录。选择「歌单」可粘贴 ID 或带 id 参数的链接。音源菜单显示上次请求结果。播放按钮试听，勾选多首后点「下载所选」。
- 直连外链由平台决定音质。直连目录选用高于 128 的档位时，先向 GD 请求对应档位，失败后尝试直连。其他平台之间按歌名和歌手一致匹配。音源可用性与提供的版本由服务方决定。
- 下载管理显示进度和速度，可暂停、继续、取消或重试。临时文件在 songs 下，服务器支持 Range 且提供强 ETag 或 Last-Modified 时，使用 If-Range 核对文件并校验分段位置和总长度。缺少标识或服务器返回完整文件时，从头下载。完成后按实际文件显示 FLAC 或估算的平均码率，并自动刷新曲库。
- 在「管理」添加音乐文件夹，递归读取其中的音频和同目录同名的歌词、封面。默认每 12 秒检查目录修改时间，有变化时重新扫描。原地修改标签可能不改变目录时间，因此约每两分钟复查一次文件。可在「管理 → 重新扫描」立即刷新。移出目录或隐藏歌曲只改变曲库视图，原文件保留。选择「… → 删除本地歌曲」并确认后，会永久删除音频和关联的封面、歌词，其他歌曲共用的文件会保留。此操作也适用于附加目录。主曲库继续使用 songs、covers、lyrics 的目录结构。
- 「更多分类」可查看最多播放、缺少资料、疑似重复、已隐藏或失效文件。疑似重复默认按歌名与歌手比较。点击「比对全库文件内容」可查找大小和 SHA-256 摘要一致的文件，标签或编码不同的版本会分开保留。可逐首隐藏，原文件保留。失效检查覆盖空文件、无法打开的文件及部分无效音频头，未做整曲解码校验。「批量补全」在主目录为缺少资料的歌曲查找封面与歌词。「… → 编辑标签」将歌名、歌手和专辑直接写入 MP3 或 FLAC，不改文件名。

- 「管理 → 导出当前列表」将当前筛选和排序后的歌曲保存为 UTF-8 M3U8。「导入歌单」按绝对路径或相对歌单的路径匹配当前曲库，跳过未匹配项并去重，重名歌单自动追加序号。
- 「管理 → 备份曲库记录」导出 JSON，包含收藏、歌单、智能歌单、播放次数、历史和歌词偏移。恢复前会显示摘要，确认后替换当前曲库记录。请另外保存音频、封面和歌词。附加目录按绝对路径关联。

### 播放与整理

- 随机模式每次切歌从当前本地曲库重新抽取，多首时排除正在播放的歌曲。「上一首」可回到最近实际播放的 100 首。「下一首播放」优先于随机和单曲循环，插播后继续当前模式。随机模式不提前选曲。
- 「设置 → 定时停止」支持 15、30、60 分钟或播完当前歌曲。歌词页每次可提前或延后 0.1 秒，点击时间值归零。调整按歌曲保存，主界面、桌面和菜单栏同步生效。

- 「设置 → 歌词染色」可选主题色、专辑色或流光渐变，应用于主界面、桌面歌词和 macOS 菜单栏。普通 LRC 按字数估算染色进度，增强 LRC 使用行内 `<分:秒.毫秒>` 标记。没有彩色封面时，专辑色沿用主题色。
- 点击底栏封面打开同步歌词，点击带时间戳的歌词跳转。歌词页和歌曲「…」菜单可单独下载歌词，已有歌词需再次点击确认替换。优先使用匹配的下载记录，否则按歌名和歌手精确匹配。主曲库保存到 `lyrics` 下，附加目录保存到音频旁的同名 `.lrc`，不改写音频或封面。读取当前曲库 `lyrics` 下的同名 LRC，纯文本歌词不支持跳转。按 Esc 收起。
- 点歌曲旁的心形收藏。点击「…」将歌曲设为下一首、加入队尾或编辑歌单归属。「最近播放」按最后一次开始播放排序，暂停后继续不重复计数。
- 播放键左侧的模式按钮在列表循环、单曲循环、顺序播放和随机播放间切换。右侧的队列按钮可查看、拖动排序和移除曲目，移出队列不会删除本地文件。
- 点击音量左侧的窗口按钮进入迷你播放器。默认置顶，可用图钉切换。主窗口和迷你窗口共用播放状态。
- 全局快捷键为 ⌃⌥⌘ + 空格（播放或暂停）、⌃⌥⌘ + ←（上一首）、⌃⌥⌘ + →（下一首）。在「设置 → 全局快捷键」输入组合键，留空禁用。播放期间检测到系统输出设备变化时暂停，休眠唤醒后仅在原输出未变且定时未到时恢复。未改变系统输出标识的耳机拔插可能无法检测。
- 收藏、歌单、历史、播放次数和队列按曲库分别保存在原有 SQLite 数据库。歌曲以文件名关联，改名后不再匹配原记录。

### 声音、主题与智能歌单

- 声音面板默认使用共享混音。原生播放可选 1× 原采样率或独占输出，仅对本次运行生效。macOS 使用 Core Audio，按曲目调整设备采样率，停止时尝试恢复。Windows 使用 WASAPI，共享原采样率需系统输出格式匹配，独占优先浮点，设备不支持时尝试 16 位 PCM。音量和音效仍然生效。独占会影响其他应用发声，设备不支持时请切回共享混音。

- 底栏波形按钮打开声音面板。可点击波形定位、观察频谱、选择十段均衡器预设或手动调节。自动均衡音量根据短时 RMS 平滑调节增益。倍速范围为 0.5–2 倍。原生解码的相邻歌曲在采样率和声道数一致、可预读下一首时支持无缝衔接或交叉淡化，其他情况按曲切换。WebKit 回退播放只支持倍速。输出设备选择会切换 macOS 系统默认输出，影响其他应用。
- 「3D 丽音」在调整音色的同时拓宽立体声声场。声场拓宽仅对原生双声道播放生效。
- 在声音面板点击「K 歌 · 切换伴奏」。首次使用在本机生成伴奏，可以继续听原唱或取消生成。完成后同一首歌按当前进度切换，可随时切回原唱。切歌后仅缓存结果。K 歌仅支持原生解码，分离结果可能有残留人声。
- 底栏「词」打开置顶歌词，拖动文字可移动窗口。右上角的设置可调整歌词字号、列表密度、唱片插画、自动扫描、音源、音质和纯色主题。设置和音效自动保存在 SQLite 中。
- 在「我的歌单」旁点「＋ → 新建智能歌单」。可组合歌手、专辑、格式、播放次数、添加时间、收藏和歌词条件，保存前显示符合全部条件的数量。选中智能歌单后可编辑或删除规则，删除歌单不影响音频文件。

### GitHub Actions 构建和发布

每次推送分支或创建、更新拉取请求时，Windows x64、macOS Intel 和 macOS Apple Silicon 三个原生环境并行执行类型检查、离线测试和打包。可在 Actions 对应运行的 Artifacts 中获取构建结果。

确认目标提交通过检查后，创建并推送形如 `v1.2.0` 的正式版本标签。工作流从标签读取版本，写入设置页、macOS 应用信息和 Windows 版本资源。三个平台都通过校验后，发布任务复核 SHA-256 并上传三个 ZIP 和 `SHA256SUMS.txt` 到 GitHub Release。macOS 使用临时签名，Windows 未签名。

#### 首次配置在线更新

在仓库外的安全目录使用 OpenSSL 3 生成一次 Ed25519 密钥对。妥善备份私钥，切勿提交到仓库。

```sh
umask 077
openssl genpkey -algorithm ED25519 -out update-private.pem
openssl pkey -in update-private.pem -pubout -outform DER | openssl base64 -A
```

在 GitHub 仓库 Settings → Secrets and variables → Actions 下配置两项。

- Variables 中的 `UPDATE_PUBLIC_KEY` 填入第二条命令输出的单行 Base64。
- Secrets 中的 `UPDATE_PRIVATE_KEY` 填入 PEM 文件完整内容，包含首尾标记。

推送正式标签时，工作流将公钥与版本写入客户端，签署并验证 `SHA256SUMS.txt`，同时发布 `SHA256SUMS.txt.sig`。缺少密钥或密钥不匹配会阻止发布。客户端先验签，再按版本和架构校验 ZIP。此签名独立于系统代码签名。

现有用户需手动安装首个内置公钥的正式版。后续版本沿用同一密钥，直接更换密钥会使旧客户端无法验签。本地开发构建仅支持检查更新。


### 可选的本地 K 歌模型

桌面版内嵌分离脚本，模型和 Python 环境单独安装。使用 Python 3.12 和 [UVR MDX-Net Inst HQ 3](https://github.com/TRvlvr/model_repo/releases/download/all_public_uvr_models/UVR-MDX-NET-Inst_HQ_3.onnx)。macOS 示例见下方。Windows 使用 `%APPDATA%\app.shengyu.player\karaoke`，解释器位于 `runner\Scripts\python.exe`。

```bash
root="$HOME/Library/Application Support/app.shengyu.player/karaoke"
python3.12 -m venv "$root/runner"
"$root/runner/bin/python" -m pip install "numpy>=2,<3" "onnxruntime==1.19.2"
curl -fL https://github.com/TRvlvr/model_repo/releases/download/all_public_uvr_models/UVR-MDX-NET-Inst_HQ_3.onnx -o "$root/inst-hq3.onnx"
```

Windows PowerShell 示例

```powershell
$root = Join-Path $env:APPDATA 'app.shengyu.player\karaoke'
py -3.12 -m venv "$root\runner"
& "$root\runner\Scripts\python.exe" -m pip install "numpy>=2,<3" "onnxruntime==1.19.2"
Invoke-WebRequest -Uri 'https://github.com/TRvlvr/model_repo/releases/download/all_public_uvr_models/UVR-MDX-NET-Inst_HQ_3.onnx' -OutFile "$root\inst-hq3.onnx"
```

脚本在推理前校验模型 SHA-256。伴奏以 44.1 kHz 双声道 WAV 缓存在系统缓存目录下的 `app.shengyu.player/inst-hq3`，每分钟约 10.6 MB。文件路径、大小或修改时间变化后会重新生成。退出程序后可以删除该缓存释放空间，原曲不会被修改。

### 从源码构建

macOS 安装 Xcode Command Line Tools、Go 1.27.5、Node.js 22.12+。首次构建需要联网获取依赖。

```bash
npm ci
npm run desktop
```

Windows x64 安装 Go、Node.js、PowerShell 7 和 MinGW-w64，在 PATH 中提供 gcc 和 windres。依次执行 `npm ci`、`npm run build`、`pwsh -File scripts/windows.ps1`。

Vue 前端由 Vite 构建。Go 内嵌 `dist` 并使用 MyGo v0.11.1 管理桌面窗口、音频、菜单和系统控制，SQLite 使用 go-sqlite3，构建时需要启用 cgo。桌面构建只打包 Go 可执行文件和应用资源。脚本对本机应用进行临时签名，不包含 Apple 公证。

运行 `npm run build` 后可执行 `go test ./...` 和 `python3 -m unittest`。在可联网环境中，运行 `SY_ONLINE=1 go test -v -run TestOnline` 可在临时目录验证搜索、下载、自动入库和标签修改。用 `go test -race ./...` 检查并发问题，用 `go test -run "^$" -bench LibraryPolling -benchmem .` 对比 334 个临时文件的完整扫描和空闲检查。修改 Go 绑定接口后在项目根目录运行 `go run . --bindings` 更新 `src/mygo.ts`。

## 本地 Web 界面

在项目目录启动服务，然后打开 [本地音乐下载器](http://127.0.0.1:8765)。

```bash
uv run --with-requirements requirements.txt python web.py
```

已安装依赖的虚拟环境可直接运行 `python web.py`。可选参数 `--save-dir ./music` 和 `--port 8765` 分别指定曲库目录和端口。

- 在顶部输入歌名或歌手，或将「歌曲」切换为「歌单」，输入歌单 ID 或含 `id=` 的链接。Web 版使用 GD 音乐台的网易云音源。
- 选择下载音质，点单曲下载按钮或勾选多首后点「下载所选」。全选仅包含已加载且尚未下载的曲目。按歌名和歌手匹配已有文件，同名版本可能共用一个文件。
- 在「下载管理」查看排队、音频、封面和歌词处理状态，失败后可以重试。搜索和下载共用 6.1 秒的接口请求间隔。关闭页面后服务继续下载，停止服务会清空队列和任务记录，已保存的文件保留。
- 在「本地曲库」筛选、排序和播放已下载的音乐。播放格式取决于浏览器支持。底部播放器可切歌、拖动进度和调节音量。

## 命令行快速开始

在项目目录运行。使用 `uv` 时，依赖会自动从 `requirements.txt` 安装：

```bash
uv run --with-requirements requirements.txt music_downloader.py 3778678
```

也可以使用 Python 3 虚拟环境：

```bash
python3 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements.txt
python music_downloader.py 3778678
```

将 `3778678` 换成你的歌单 ID。歌单分享链接带有 `id=` 时，填这个参数对应的纯数字即可。省略歌单 ID 会使用示例歌单 `3778678`。

## 常用命令

以下示例假设已激活虚拟环境。使用 `uv` 时，把每行开头的 `python` 换成 `uv run --with-requirements requirements.txt`。

```bash
# 请求无损音质，并保存到指定目录
python music_downloader.py 3778678 --bitrate 999 --save-dir ./music

# 为指定歌单中已经下载的歌曲补歌词和封面
python music_downloader.py 3778678 --save-dir ./music --lyrics-only --cover-only

# 查看全部参数
python music_downloader.py --help
```

单独使用 `--lyrics-only` 或 `--cover-only` 可只补一种资源。两个模式都只处理已经下载的歌曲，并将对应资源一并补入受支持的音频标签。

## 参数

| 参数 | 默认值 | 用途 |
| --- | --- | --- |
| `playlist_id` | `3778678` | 歌单 ID，纯数字 |
| `-o` / `--save-dir` | `./music` | 输出目录，相对于运行命令的位置 |
| `-s` / `--source` | `netease` | 音源，歌单和曲目能否解析取决于接口支持 |
| `-b` / `--bitrate` | `320` | 可选 `128`、`192`、`320`、`740`、`999`，后两档为无损请求档位，实际音质由接口返回决定 |
| `-d` / `--delay` | `6.1` | API 请求间隔，单位为秒，最小值为 `5` |
| `-t` / `--timeout` | `30` | 网络请求超时，单位为秒 |
| `--lyrics-only` | 关闭 | 仅给已有音频补歌词 |
| `--cover-only` | 关闭 | 仅给已有音频补封面 |

## 输出和播放器

同一首歌使用相同的主文件名，封面扩展名由实际图片格式决定。

```text
music/
├── songs/
│   └── 江南 - 林俊杰.mp3
├── lyrics/
│   └── 江南 - 林俊杰.lrc
└── covers/
    └── 江南 - 林俊杰.jpg
```

- 歌名和歌手从歌单字段分别写入音频标签。
- MP3 内嵌封面和歌词。LRC 有时间戳时，还会写入同步歌词标签。FLAC 使用原生封面块和保留时间戳的 `LYRICS` 标签。
- 其他音频格式仍会保存独立的封面和 LRC。能否显示同步歌词取决于播放器对标签或外部 LRC 的支持。
- 已导入 MyGo Music 的歌曲更新标签后，在 **设置 → 本地文件 → 重新扫描** 里刷新曲库。

重复运行时，已有音频、歌词和封面文件会跳过下载；已有音频仍可补写缺少的标签。单首失败会继续处理后续歌曲，运行结束时会汇总失败数量。

音源接口由 [GD 音乐台](https://music.gdstudio.org/) 提供。
