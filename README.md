# LAPLACE Chat osu! 点图助手

基于 [LAPLACE Event Bridge](https://laplace.live/chat/event-bridge) 的 Bilibili 直播弹幕 **osu! 自动点图与铺面下载工具**，使用 **Go** 单文件编译，内置 **Material Design 2** 风格 Web 控制台。

## 主要功能

- **多格式弹幕识别**（普通弹幕与醒目留言 Super Chat，自动过滤红包/自动弹幕）：
  - `osu 4274117` / `!osu 4274117`
  - `osu.ppy.sh/b/4274117` / `https://osu.ppy.sh/beatmaps/4274117`
  - `osu.ppy.sh/s/2041750`
  - `osu.ppy.sh/beatmapsets/2041750#osu/4274117`
- **多镜像源自动解析与回退下载**：
  - 自动将单图 ID（`beatmapId`）解析为铺面集 ID（`beatmapsetId`），依次尝试 **Sayobot → osu.direct**。
  - 按 **Sayobot → Nerinyan → osu.direct** 顺序下载 `.osz`，校验 ZIP 文件头（`PK\x03\x04`）后原子落盘；所有临时下载文件（`.tmp`）统一保存在当前目录的 `./downloads`。
  - 支持同铺面集冷却去重、无视频版本（`NO_VIDEO`）与本地已存在铺面复用。
- **自动检测 osu! 版本并定向导入（Windows）**：
  - 实时检测当前运行的 osu! 是 **Stable** 还是 **lazer**，直接调用当前运行版本的 `osu!.exe` 导入 `.osz`，**不使用系统默认文件关联**（避免在玩 lazer 时误拉起 Stable）。
  - 检测到 **osu! 未运行**时，不会强行启动游戏，而是自动将 `.osz` 放入 osu! Stable 的 `Songs` 目录（支持 `OSU_SONGS_DIR` 指定或自动探测）。
- **Material Design 2 Web UI（实时响应）**：
  - 默认监听 `http://127.0.0.1:9697`，通过 WebSocket 实时推送 Bridge 状态、当前 osu! 版本、点图队列与下载结果。
  - 支持手动输入弹幕格式测试下载、一键导入已下载 `.osz`、打开下载目录、清空历史记录。
  - 在 Web UI 中修改设置会实时写入 `.env` 并立即生效（含热重连 Event Bridge）。
- **点图历史持久化**：
  - 点图记录自动原子保存至 `./history.json`（默认保留最近 500 条），重启后自动恢复。
- **OBS 网页悬浮窗（Browser Source）与 tosu 自动消队列**：
  - 内置 `#39C5BB`（70% 不透明度）纯色网页悬浮窗 `http://127.0.0.1:9697/overlay`，实时显示当前未游玩的排队列表与点歌用户名。
  - 自动读取 `tosu`（默认 `http://127.0.0.1:24050/json`）的当前游玩状态与铺面信息：当游玩队列中的铺面时自动置顶并标注 **`正在游玩`**；打完进入结算页（或游玩满 15 秒退出 / 切到下一张图）后自动标记为已玩并移出 OBS 排队，同时也支持在主控制台手动勾选或一键清空排队。

## OBS 悬浮窗使用方式

在 OBS 中添加 **浏览器（Browser Source）** 源：

- **URL**：`http://127.0.0.1:9697/overlay`（也可在 Web UI 右上角一键复制/预览）
- **推荐尺寸**：宽 `460`，高 `600`（背景默认透明，直接叠加在游戏画面上）
- **可选 URL 参数**：
  - `limit=8`（最多显示条数，超出部分显示“还有 N 首在队列中”）
  - `title=点歌排队队列`（自定义标题栏文字）
  - `hideEmpty=1`（队列为空时自动隐藏整个悬浮窗）

示例：`http://127.0.0.1:9697/overlay?limit=6&hideEmpty=1`

## 快速开始

### 1. 启动 LAPLACE Event Bridge 服务端

本工具作为 Event Bridge 客户端运行，请先启动以下任一桥接服务（默认地址 `ws://localhost:9696`）：
- 官方独立二进制 `leb-server`（配合 [LAPLACE Chat](https://chat.laplace.live) 控制台使用）
- 或 `laplace-event-fetcher` v2.2.0+（开启 Bridge 模式）

### 2. 运行本程序

```powershell
.\dist\laplace-chat-osu.exe
```

启动后会自动连接 `BRIDGE_URL` 并打开浏览器访问 `http://127.0.0.1:9697`。

## 配置说明（`.env`）

可复制 [.env.example](.env.example) 为 `.env`，或直接在 Web UI 右上角“设置”弹窗中修改并实时保存：

| 变量名 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `BRIDGE_URL` | `ws://localhost:9696` | LAPLACE Event Bridge WebSocket 地址 |
| `BRIDGE_TOKEN` | *(空)* | 鉴权 Token（可选） |
| `ROOM_ID` | `0` | 仅监听指定 B 站直播间房间号，`0` 表示监听全部房间 |
| `DOWNLOAD_DIR` | `./downloads` | 铺面保存目录（临时 `.tmp` 文件也固定下载在 `./downloads`） |
| `OSU_SONGS_DIR` | *(自动检测)* | osu! Stable 的 `Songs` 目录，当 osu! 未运行时自动将 `.osz` 放入此处 |
| `HISTORY_FILE` | `./history.json` | 点图记录持久化文件路径 |
| `AUTO_OPEN` | `true` | 当 osu! 运行中时，下载完成后是否自动定向导入到当前打开的 osu! 版本 |
| `NO_VIDEO` | `false` | 优先下载无背景视频（No-Video）版本 |
| `COOLDOWN_MS` | `10000` | 同一个铺面集 ID 的冷却时间（毫秒） |
| `LISTEN_SUPERCHAT` | `true` | 是否同时解析醒目留言（Super Chat）中的点图 |
| `TOSU_URL` | `http://127.0.0.1:24050/json` | tosu JSON 接口地址，用于识别正在游玩的谱面并自动推进排队（留空关闭） |
| `WEB_PORT` | `9697` | 本地 Web UI 监听端口 |
| `OPEN_WEB_UI` | `true` | 启动时自动在浏览器中打开 Web UI |

## 从源码构建与测试

### 环境要求

- [Go](https://go.dev/) 1.23+
- [Bun](https://bun.sh/)（用于构建 `web/` 目录下的 React + MUI 前端）

### 一键构建

```powershell
# 首次构建前安装前端依赖
cd web
bun install
cd ..

# 构建 Web UI 及 dist/laplace-chat-osu.exe
.\build.ps1
```

### 运行测试

```powershell
go test -v ./...
```

## 项目结构

```text
.
├── cmd/laplace-chat-osu/     # 主程序入口与任务队列协调
├── internal/
│   ├── bridgeclient/         # LAPLACE Event Bridge WebSocket 客户端与重连
│   ├── config/               # .env 与环境变量配置加载/保存
│   ├── downloader/           # Sayobot / Nerinyan / osu.direct 解析、下载与定向导入
│   ├── osudetect/            # Windows osu! Stable/lazer 进程检测与 Songs 目录探测
│   ├── parser/               # 弹幕铺面命令与链接解析
│   ├── tosu/                 # tosu /json 轮询与排队自动推进状态机
│   └── webui/                # HTTP/WebSocket API、历史记录持久化与 go:embed 前端产物
├── web/                      # React + TypeScript + MUI v5 (MD2) 前端源码
├── build.ps1                 # 一键构建脚本
└── .env.example              # 配置示例
```

## 致谢

- 事件桥接协议与生态来自 [LAPLACE Chat](https://chat.laplace.live)。
- 铺面镜像与元数据接口感谢 [Sayobot](https://osu.sayobot.cn/)、[Nerinyan](https://nerinyan.moe/) 与 [osu.direct](https://osu.direct/)。
