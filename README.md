<div align="center">

<img src="resources/icon.png" width="96" alt="Flick 图标">

# Flick · 刷词

**像刷短视频一样背单词。** 一张卡片一个词，往哪边滑就是哪个答案。

A swipe-to-review flashcard app for Anki decks, scheduled with FSRS-6.

[![License: MIT](https://img.shields.io/badge/license-MIT-179838)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![MyGo](https://img.shields.io/badge/MyGo-0.10-179838)
![Platforms](https://img.shields.io/badge/platforms-Windows%20·%20macOS%20·%20Linux%20·%20Android%20·%20Web-555)

[功能](#功能) · [快速开始](#快速开始) · [构建发布版](#构建发布版) · [项目结构](#项目结构) · [参与开发](#参与开发)

</div>

<p align="center">
  <img src="docs/screenshots/overview.png" alt="首页、滑动作答、词库、统计、记忆算法" width="100%">
</p>

## 为什么做 Flick

Anki 很强，但每张卡都要在四个按钮里点一个。Flick 把这一步换成手势：卡片占满屏幕，点一下翻面，滑一下作答。排期用和 Anki 一样的 FSRS-6，牌组直接从 Anki 导入。

## 功能

**滑动作答**
- 上滑 **记得**、左滑 **忘了**、右滑 **简单**、下滑 **模糊**，点卡片翻面，没有底部按钮
- 拖动时卡片显示这个方向的答案和下次见面的时间，拖回去就能取消
- 方向可以换成别的预设，也可以自己指定
- 第一次使用会演示手势；桌面上可以用方向键作答、空格翻面、`Ctrl/⌘ + Z` 撤销
- 刷词时能收藏、撤销，也能锁定卡片：锁定后只能翻面，不会误滑作答，也不会退出刷词页

**导入 Anki 牌组**
- 支持 `.apkg` 和 `.colpkg`（新旧格式都行），带图片和音频，可以自动发音
- 点 **+** 选择文件、把文件拖进窗口，或者双击文件用 Flick 打开

**记忆算法：FSRS-6**
- 和 Anki 25.09 一样的 FSRS-6 排期
- 攒够 20 次复习后，可以 **按你的记录调整** 参数（移植自 fsrs-rs 5.1.0）
- 能调目标记住率、新词和重学步骤、最长间隔；页面上直接画出遗忘曲线和每个答案的间隔

**专题**
- 底部的「专题」页放着内置的主题词包：英语的食物 50 词、不规则动词 50 个、出行旅行 40 词，葡语的食物 50 词、现在时和过去时动词变位
- 点开能看到包里的全部词，一键加入后变成「专题」下的牌组，和导入的牌组一样按 FSRS 排期

**词库与统计**
- 搜索单词或释义，按新词、学习中、已掌握、收藏、已暂停筛选
- 单词详情能看到现在被记住的概率，可以收藏、暂停、重新学习
- 按天、周、月统计刷词时长，还有连续天数、记住率、未来 7 天的复习量

**其他**
- 浅色、深色、跟随系统
- 每天的新词数、复习上限，一天从几点开始
- 单词和进度只存在本机，不用账号，不联网

<p align="center">
  <img src="docs/screenshots/dark.png" alt="深色模式" width="62%">
</p>

## 快速开始

需要 [Go](https://go.dev/dl/) 1.27.3 或更新的版本。[MyGo](https://github.com/egoist/mygo) 已经写在 `go.mod` 的 `tool` 里，不用另外安装。

```sh
git clone https://github.com/yuhangf2333/Flick.git
cd Flick
go tool mygo dev          # 桌面版，改代码会自动重载
```

其他运行方式：

```sh
go tool mygo dev -web                 # 浏览器版（词库只在内存里，刷新就清空）
go tool mygo dev -platform android    # 在连接的安卓设备或模拟器上运行
go tool mygo doctor                   # 检查开发环境还缺什么
```

打开后点 **+** 导入一个 Anki 牌组，再点 **开始刷**。

## 构建发布版

```sh
go tool mygo build -platform windows/amd64     # Windows：可执行文件和安装程序
go tool mygo build -platform darwin/universal  # macOS：.app 和 .dmg（签名要在 macOS 上做）
go tool mygo build -platform linux/amd64       # Linux：tar.gz、deb、rpm
go tool mygo build -platform web               # 浏览器版：静态网站
go tool mygo build -platform android/arm64     # 安卓：.apk 和 .aab
```

产物都在 `build/` 下。MyGo 不需要 cgo，可以在任何系统上编译到其他平台。

**安卓** 需要 JDK 17 和 Android SDK。`.mygo/android/gradlew.bat` 是手写的，MyGo 生成的安卓项目里没有它；删掉 `.mygo` 重新生成后要把它放回去。

> 目前主要在 Windows、浏览器和安卓上测过。macOS、Linux 和 iOS 由 MyGo 支持，但还没实际测试，欢迎反馈。

## 项目结构

```
.
├── *.go                  界面：首页、刷词、词库、专题、统计、设置
├── topics_data.go        专题词包的内容
├── internal/
│   ├── library/          排期（FSRS-6 和参数优化）、存储、队列、撤销、统计
│   ├── anki/             读取 .apkg / .colpkg
│   ├── cardview/         渲染卡片内容
│   └── sqlitefile/       纯 Go 的只读 SQLite 解析，不依赖 cgo
├── assets/               像素字体、图标
├── resources/            应用图标
├── docs/screenshots/     README 截图
└── mygo.json             应用名、包名、文件关联
```

## 参与开发

欢迎提 Issue 和 Pull Request。提交前请跑一遍测试：

```sh
go test ./...
```

界面测试用 MyGo 的无窗口测试器直接点按钮、滑卡片。想看各个页面的截图，设置 `SCREENSHOT_DIR` 后跑截图测试（`ANKI_PACKAGE` 可以指向你自己的牌组）：

```sh
SCREENSHOT_DIR=shots go test -run TestScreenshots .
```

## 致谢

- [MyGo](https://github.com/egoist/mygo)：原生控件和跨平台构建
- [FSRS](https://github.com/open-spaced-repetition)：记忆算法。参数优化移植自 [fsrs-rs](https://github.com/open-spaced-repetition/fsrs-rs) 5.1.0（BSD 3-Clause，许可声明保留在 `internal/library/optimizer.go`），排期对照 [py-fsrs](https://github.com/open-spaced-repetition/py-fsrs) 验证
- [Anki](https://apps.ankiweb.net/)：牌组格式。Flick 是独立项目，和 Anki 没有关联
- [kubai-icons](https://github.com/kubai087/kubai-icons)：图标（MIT，见 `assets/icons/LICENSE`）
- [Pixelify Sans](https://fonts.google.com/specimen/Pixelify+Sans)：数字用的像素字体（SIL OFL 1.1，见 `assets/fonts/PixelifySans-OFL.txt`）

## 许可证

[MIT](LICENSE)。第三方代码和素材沿用各自的许可证，见上面的致谢。
