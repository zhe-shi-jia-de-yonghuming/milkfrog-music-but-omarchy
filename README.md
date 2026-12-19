# milkfrog-music-but-omarchy

个人在 **Omarchy**（Arch Linux + Hyprland）环境下自用的 [奶蛙音乐（MilkFrog Music）](https://github.com/MilkFrogDevGroup/milkfrog-music) 定制分支。

> [!IMPORTANT]
> **非 Omarchy 环境的机器，请直接使用原版 [MilkFrogDevGroup/milkfrog-music](https://github.com/MilkFrogDevGroup/milkfrog-music)**（官网与多平台安装包见 <https://music.naiwagroup.bond/>），不要使用本仓库。
> 本仓库针对个人 Omarchy 桌面环境增加了对 Omarchy 主题目录、透明度切换状态以及 Hyprland 的依赖，不对其他系统或桌面环境提供兼容保证。

## 关于原版

原版 [MilkFrogDevGroup/milkfrog-music](https://github.com/MilkFrogDevGroup/milkfrog-music) 是基于 [MyGo](https://github.com/egoist/mygo) 构建的原生网易云音乐客户端，播放器、多音源、歌词、补源、缓存下载等基础功能均来自上游，具体介绍与安装方式请直接查阅上游仓库。

## 本分支新增内容

在原版基础上，本分支为 Omarchy 桌面增加了以下定制功能：

1. **全局字体大小调整（设置 → 通用 → 字体）**
   - 默认选择「跟随系统」，实时读取系统文本缩放比例（对应 Omarchy 的 `omarchy display text size` / `text-scaling-factor`），解决系统缩放后原生控件与界面文字比例不一致的问题。
   - 支持单独选择 `80%`–`150%` 档位覆盖，也可随时恢复「跟随系统」；刘海窗与桌面歌词保持独立设置不受影响。

2. **Omarchy 实时主题与窗口透明度皮肤（设置 → 通用 → 外观 → `Omarchy`）**
   - **实时配色**：读取 `~/.local/state/omarchy/current/theme/colors.toml` 与 `shell.toml`，通过 Linux `inotify` 监听主题切换（零轮询），切换 Omarchy 主题时主窗口与设置窗口即时换色，并内置对比度保底。
   - **实时透明度**：在 Omarchy 环境下启用窗口 RGBA 透明通道，通过 `inotify` + Hyprland 事件套接字监听 `~/.local/state/omarchy/toggles/hypr/` 与 `configreloaded`，实时跟随 Omarchy 的 `opaque` / `transparent` / `glassy` 窗口透明度模式；背景与侧栏配合 Hyprland 模糊通透显示，文字、封面与控件保持不透明，并尊重系统「降低透明度」设置。

## 效果展示

### 跟随 Omarchy 主题实时换色与透明效果

切换 Omarchy 系统主题后，播放器会自动同步配色与窗口透明度（深色与浅色主题均可实时切换）：

| Everforest（深色 · 半透明） | Catppuccin Latte（浅色 · 半透明） |
| :---: | :---: |
| ![Omarchy Everforest 深色主题](docs/shots/omarchy-theme-everforest.png) | ![Omarchy Catppuccin Latte 浅色主题](docs/shots/omarchy-theme-catppuccin-latte.png) |

在 **设置 → 通用 → 外观** 中选择 **Omarchy** 即可启用：

![设置 → 通用 → 外观中的 Omarchy 皮肤](docs/shots/omarchy-settings-appearance.png)

### 全局字体大小调整（设置 → 通用 → 字体）

同一窗口尺寸下，从 `100%`、跟随系统（示例 `136%`）到手动 `150%` 的实际缩放效果对比：

| 100%（标准） | 跟随系统（当前 136%） | 手动调整至 150% |
| :---: | :---: | :---: |
| ![字体大小 100%](docs/shots/font-size-100.png) | ![字体大小 跟随系统 136%](docs/shots/font-size-136.png) | ![字体大小 150%](docs/shots/font-size-150.png) |

## 运行与构建

### 依赖要求

- Omarchy 桌面环境（Arch Linux + Hyprland + `hyprctl` + `xdg-desktop-portal`）
- Go 1.27.3+（以 `go.mod` 为准）、`bash`、`patch`、GTK3、`libsecret`、PulseAudio / PipeWire

### 常用命令

构建与测试需通过 `scripts/with-mygo-fix.sh` 应用 `patches/` 中的 MyGo 补丁（不会修改本地 Go 模块缓存与 `go.mod`）：

```bash
scripts/with-mygo-fix.sh go tool mygo dev         # 开发模式运行
scripts/with-mygo-fix.sh go tool mygo build       # 构建打包到 build/
scripts/with-mygo-fix.sh go test ./internal/...   # 运行测试
```

## 致谢与许可证

- 上游项目：[MilkFrogDevGroup/milkfrog-music](https://github.com/MilkFrogDevGroup/milkfrog-music)（原版奶蛙音乐，fork 自 [egoist/mygo-music](https://github.com/egoist/mygo-music)，基于 [MyGo](https://github.com/egoist/mygo)）
- 本项目与网易云音乐官方无关，音乐版权归各权利人所有。
- 许可证沿用上游：[AGPL-3.0](LICENSE)
