# Pic Conv

<p align="center">
  <img src="assets/icon_square.png" alt="Pic Conv Logo" width="120" />
</p>

<p align="center">一个专注于“批量图片转 JPG”的轻量桌面工具（Go + Fyne）</p>

## 简介

Pic Conv 用于递归扫描指定目录中的图片，并将非 JPG 格式批量转换为高质量 JPG。

它适合处理下载素材、截图、相册备份、格式兼容等场景，目标是尽量少配置、少等待、少打断。

## 功能特点

- 一键批量转换：递归扫描目录及子目录
- 高质量输出：统一导出 `quality=95` 的 JPG
- 格式覆盖广：支持 `avif`、`webp`、`png`、`gif`、`bmp`、`tif/tiff`、`jpg/jpeg`
- 安全防覆盖：若同名 JPG 已存在，自动输出 `*_converted.jpg`
- 可选清理原图：转换成功后可自动删除原文件，默认开启
- 不卡界面：并发转换，实时更新进度和日志
- 桌面体验：暗色主题、窗口状态记忆、系统托盘（Windows）
- Windows 原生目录选择：使用系统原生文件夹选择窗口，界面更贴近 Win11
- 配置持久化：窗口状态会保存在 exe 同目录，便于打包分发和迁移

## 适用场景

- 批量整理下载素材、截图、相册备份
- 将 `avif`、`webp`、`tiff` 等格式统一转为 JPG，便于上传或兼容老软件
- 给不支持新格式的系统或工具做格式预处理

## 快速开始

### 环境要求

- Windows 10 / Windows 11
- Go `1.23+`

### 本地运行

```powershell
go mod tidy
go run .
```

### 使用步骤

1. 启动程序
2. 点击“选择目录”
3. 按需勾选“转换成功后删除原图（谨慎）”
4. 点击“一键转换”
5. 在“运行状态”和“处理日志”查看进度与结果

## 转换规则

- `jpg/jpeg` 文件会被自动跳过
- 其他受支持格式会转换为同路径下的 `.jpg`
- 若目标同名 JPG 已存在，则输出 `*_converted.jpg`
- 解码失败、权限错误等文件会记录失败日志，不影响后续任务

## Windows 打包

### 一键 GUI 打包

```powershell
.\build_windows_gui.ps1
```

### 打包输出

- 成品会输出到 `dist/PicConv.exe`
- 构建过程中生成的 `.gocache/`、`.gotmp/`、`.gomodcache/` 都是临时目录，可安全删除

### 打包依赖

- `ffprobe`：读取 `01.ico` 尺寸
- `ffmpeg`：裁切并生成图标资源
- `windres`：生成 `icon_windows.syso`
- 根目录存在 `01.ico`

### 手动构建

```powershell
go build -buildvcs=false -trimpath -ldflags "-H=windowsgui -s -w" -o dist/PicConv.exe .
```

## 项目结构

- `main.go`：GUI 和批量转换核心逻辑
- `folder_picker_windows.go`：Windows 原生目录选择器
- `folder_picker_nonwindows.go`：非 Windows 平台的目录选择回退实现
- `window_state.go` / `window_state_windows.go` / `window_state_nonwindows.go`：窗口状态保存与恢复
- `build_windows_gui.ps1`：Windows GUI 打包脚本
- `dist/`：打包输出目录
- `assets/`：应用图标资源
- `需求.md`：原始需求说明

## 常见问题

### 为什么有些文件没有被转换？

- 文件本身已是 `jpg/jpeg`，会按规则跳过
- 文件损坏、无权限访问或格式解码失败，会写入日志

### 删除原图安全吗？

- 仅在转换成功后才会删除原图
- 建议先在样例目录验证，再处理正式数据

### 支持拖拽目录吗？

- 当前版本通过“选择目录”方式指定输入路径

## 注意事项

- 扫描范围为所选目录及其全部子目录
- 大批量转换前建议先备份重要数据
- 项目当前未提供自动更新机制，建议用发布包替换升级
- 配置文件 `.pic_conv_window_state.json` 会保存在程序目录下

