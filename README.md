# Printailcat

**Printailcat** 是一款基于 [`tailcat`](https://github.com/tailscale/tailcat)（WireGuard 加密 + `magicsock` NAT 穿透 + DERP 中继）的开源跨网络 P2P 打印机发现与共享桌面应用。无需 Tailscale 账号、无需自建服务器、无需配置路由器端口转发，即可在不同网络之间安全发现并使用本地 USB 打印机、Windows 共享打印机及局域网网络打印机。

[![CI](https://github.com/faye25tom/printailcat/actions/workflows/ci.yml/badge.svg)](https://github.com/faye25tom/printailcat/actions/workflows/ci.yml)
[![Release](https://github.com/faye25tom/printailcat/actions/workflows/release.yml/badge.svg)](https://github.com/faye25tom/printailcat/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

---

## 核心特性

- **零账号纯 P2P 穿透**：直接内置 `tailcat` 数据平面，开机生成持久化 WireGuard 密钥与固定 `tc...` 地址；采用「5 分钟临时配对窗口 + 6 位一次性 PIN + 公钥白名单」纯 P2P 配对，未授权设备默认拒绝，支持随时吊销。
- **全面兼容 Windows USB / SMB 共享打印机**：Host 端自动枚举本机 USB、Windows 共享及局域网 mDNS (`_ipp._tcp` / `_pdl-datastream._tcp`) 打印机，内置纯 Go **虚拟 IPP Everywhere 服务器**与 **Wasm PDFium (`go-pdfium` + `wazero`) + Win32 GDI 渲染桥接**，完全免安装第三方 PDF 软件或外部 DLL，客户机无需安装任何厂商 USB 驱动。
- **系统原生免驱自动发现与一键装机**：Client 端分配持久化固定本地端口，并通过 mDNS 重广播暴露为标准局域网打印机；同时提供 **一键「添加到本机」** 功能，支持 **原厂驱动模式（固定 RAW TCP 端口 + 驱动选择器 / `.inf` 自动安装 / Windows 安装向导，兼容 Win7–11）** 与 **免驱 IPP 模式**；开启「向局域网共享」后同 Wi-Fi 下的手机（AirPrint / Mopria）也可直接打印。
- **老旧机型与服务器全覆盖**：
  - **Windows 10/11、macOS、Linux**：Wails v2 原生桌面应用 + 系统托盘常驻。
  - **Windows 7 / 8 专版**：独立免 WebView2 构建（`cmd/legacy` + `XTLS/go-win7`），内置 Mozilla CA 根证书、兼容 IE8–IE11 控制台、系统托盘后台常驻及 `printailcat.log` 诊断日志。
  - **无头模式 (`--headless`)**：适用于树莓派、NAS、Linux 服务器长期挂机共享打印机。

---

## 架构概览

```mermaid
flowchart LR
    subgraph Host["打印机所在网络 (Host)"]
        USB["USB / Windows 共享打印机\n(Win32 Spooler + GDI)"]
        CUPS["macOS / Linux CUPS"]
        LAN["局域网 IPP / RAW 9100"]
        VIPP["虚拟 IPP Everywhere 服务\n+ Wasm PDFium 渲染"]
        TSRV["tailcat Server\n(WireGuard + DERP / P2P)"]
        USB --> VIPP
        CUPS --> VIPP
        VIPP --> TSRV
        LAN --> TSRV
    end

    subgraph Client["异地使用端 (Client)"]
        TCLI["tailcat Client\n(本地端口代理)"]
        MDNS["本地 mDNS 广播\n(_ipp._tcp)"]
        OS["Windows / macOS / Linux\n系统打印对话框 & 快速打印"]
        TCLI --> MDNS --> OS
        TCLI --> OS
    end

    TSRV <== "P2P 加密隧道 (无账号/无控制面)" ==> TCLI
```

---

## 下载与安装

前往 [GitHub Releases](https://github.com/faye25tom/printailcat/releases) 下载对应平台软件包：

| 平台 | 文件名 | 说明 |
| :--- | :--- | :--- |
| **Windows 10 / 11 (x64)** | `Printailcat-Setup-amd64.exe` / `.zip` | 安装包或绿色便携版（含系统托盘） |
| **Windows 7 / 8 (x64 / x86)** | `Printailcat-Win7-amd64.exe` / `386.exe` | 兼容老旧机型，免 WebView2，自带托盘与本地控制台 |
| **macOS (Apple Silicon & Intel)** | `Printailcat-macos-universal.dmg` | 通用二进制原生应用 |
| **Linux 桌面 (x64)** | `Printailcat-linux-amd64.tar.gz` | 桌面端（依赖 GTK3 / WebKit2GTK 4.1） |
| **Linux 服务器 / 树莓派 / NAS** | `printailcatd-linux-amd64` / `arm64` | 轻量单文件无头服务（支持 `--headless`） |

> **Windows 7 使用提示**：请确保系统已安装基础根证书与 TLS 1.2 补丁（KB3140245），双击运行后点击右下角系统托盘图标即可打开控制台。
> **Windows 防火墙提示**：首次运行时请在系统防火墙弹窗中允许访问“专用网络”，以便本机 mDNS 正常发现与广播打印机。

---

## 快速上手

1. **在打印机所在电脑（Host）**：打开 Printailcat → 进入「本机共享」→ 确认目标打印机处于「已共享」状态 → 点击「生成配对码」。
2. **在异地使用电脑（Client）**：打开 Printailcat → 进入「远端打印机」→ 点击「配对新主机」→ 粘贴邀请链接（或输入 `tc...` 地址与 6 位 PIN）。
3. **开始打印**：
   - **一键添加到本机（推荐）**：在远端打印机卡片点击「添加到本机」，可选择 **原厂驱动模式 (RAW)**（支持选取本机驱动、指定 `.inf` 或调用 Windows 驱动向导，完整保留双面/纸盒/高速排版）或 **免驱 IPP 模式**，安装后即可在 Word / WPS / Chrome 直接选择该打印机；
   - **快速打印文件**：直接在 Printailcat 卡片上点击「快速打印文件」，选择 PDF、图片或文本文件即可零驱动直出；
   - **手机/同网段发现**：开启系统设置中的「向本机所在局域网广播」，同 Wi-Fi 手机即可自动发现。

### 无头服务器模式（Linux / NAS / 树莓派）

```bash
./printailcatd --headless --addr 127.0.0.1:17890
```

如需在局域网其他电脑管理配置，可将 `--addr` 设为 `0.0.0.0:17890`（注意仅在可信内网使用）。

---

## 本地开发与构建

前置依赖：Go 1.27+、Node.js 20+、pnpm、Wails v2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)。

```bash
# 1. 构建前端资源（Wails 与 Win7/无头版共用）
pnpm --dir frontend install
pnpm --dir frontend build

# 2. 运行后端单元测试与集成测试
go test -v ./...

# 3. 构建 Wails 桌面端
wails build

# 4. 构建 Windows 7 / 无头单文件版本
go build -o build/bin/printailcat-legacy ./cmd/legacy
```

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
