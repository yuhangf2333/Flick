# 刷词

像刷抖音一样刷 Anki 单词。用 [MyGo](https://github.com/egoist/mygo) v0.10.0 的原生 UI 写成，纯 Go，同一份代码可编译到桌面、浏览器（wasm）、Android、iOS。

## 运行

```sh
go tool mygo dev                    # 桌面版，改代码自动重载
go tool mygo dev -web               # 浏览器版
go tool mygo dev -platform android  # 安卓（需要 Android Studio 的 SDK + NDK）
go test ./...
```

## 手机版

同一份代码就是手机版：界面按手机写（底部标签、页面栈、安全区域、手指滑动），桌面和浏览器里也是同样的窗口。

```sh
go tool mygo doctor                     # 看缺什么
go tool mygo dev -platform android      # 需要 Android SDK + NDK（Android Studio › SDK Manager）
go tool mygo build -platform android    # 生成 .apk 和 .aab
go tool mygo dev -platform ios          # 需要 Mac + Xcode
```

这台电脑上已经装好（2026-11-29）：`%LOCALAPPDATA%\Android\Sdk`（Android 36、build-tools 36、NDK r30、platform-tools）和 `%LOCALAPPDATA%\Android\jdk-17`。构建前设好 JDK：

```powershell
$env:JAVA_HOME = "$env:LOCALAPPDATA\Android\jdk-17"
go tool mygo build -platform android/arm64    # 给手机：build/android/douyin-word-0.1.0.apk，约 15 MB
go tool mygo build -platform android/amd64    # 给 MuMu 等 x86_64 模拟器
go tool mygo build -platform android          # 三种 CPU 都打进一个 APK，约 43 MB
```

安装包的大头是 Go 编出来的 `libmygoapp.so`：每种 CPU 一份，约 13 MB（已经去掉调试信息）。安卓要求它在 APK 里不压缩存放，所以三种 CPU 合在一起就是 40 MB 多。现在的手机都是 arm64，只打 arm64 就够了；上架 Google Play 用 `.aab`，商店会按手机只下发对应的那一份。

MyGo v0.10.0 的安卓模板只带了 Unix 的 `gradlew`，Windows 上却要运行 `gradlew.bat`，所以 `.mygo/android/gradlew.bat` 是手写补上的（它直接运行模板里的 `gradle-wrapper.jar`）；删掉 `.mygo` 后要再放回去。`.mygo/android` 里的其他 Gradle 文件每次构建都会被 MyGo 重写，改了也会被覆盖。

在 MuMu 模拟器上试（先用 android/amd64 构建）：

```powershell
& 'D:\software\MuMuPlayer\nx_main\MuMuManager.exe' control -v 0 launch
& "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe" connect 127.0.0.1:16384
& "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe" -s 127.0.0.1:16384 install -r build\android\douyin-word-0.1.0.apk
```

截图测试会按 iPhone 的屏幕（393×852，刘海和底部横条）画一遍：`SCREENSHOT_DIR=... go test -run TestScreenshots`，文件名以 `p` 开头。

## 结构

| 目录 | 作用 |
|---|---|
| `internal/sqlitefile` | 纯 Go 只读 SQLite 解析器（不需要 cgo，wasm 也能用），读 Anki 的集合数据库 |
| `internal/anki` | 读 `.apkg` / `.colpkg`：新格式（`collection.anki21b` + zstd + protobuf 媒体清单）和旧格式（`collection.anki21`/`anki2` + JSON）；移植了 Anki 的模板渲染、挖空、振假名等过滤器 |
| `internal/cardview` | 把卡片 HTML 转成原生 UI 能画的段落、图片、发音、分隔线 |
| `internal/library` | 本地词库：合并导入（按 GUID 去重、保留已有进度）、Anki 进度换算成日期、媒体文件；桌面/手机存 `library.json`，浏览器暂存内存 |
| `shell.go` | 一个窗口：底部四个标签（刷词、词库、统计、设置），上面一层层的页面（刷卡、卡片页）由 `ui.Router` 管，安卓返回键和 iOS 左边缘轻扫都能返回；手机上在安全区域内布局 |
| `home.go` | 刷词：今天的目标刻度条、开始刷的卡片、牌组列表 |
| `words.go` | 词库：搜索（忽略大小写和重音）、按状态筛选、收藏；卡片页（两面、记住的可能、复习记录、收藏/暂停/重新学习） |
| `stats.go` | 统计：刷词时长（日/周/月）、连续打卡日历、记住率、接下来 7 天要复习、今天的队列 |
| `settings.go` | 设置是一个目录：学习（每天的量、记忆算法、滑动方向）、显示（卡片与声音、外观）、数据（牌组）、帮助（怎么刷、关于），每项点进去是自己的页面（`/settings/{section}`） |
| `memory.go` `fit.go` | 设置 › 记忆算法：一个词的遗忘曲线和它哪天回来、目标记住率；“按你的记录调整”：攒够复习后在后台把 FSRS-6 的 21 个参数拟合到自己的记录（和 Anki 的优化器一样），显示进度、默认参数和新参数各自的预测偏差，用或不用、恢复默认 |
| `swipes.go` | 四个方向各是什么答案（设置 › 滑动方向：三种预设，或点某个方向换答案，总是一个方向一个答案；键盘方向键跟着变），和“怎么刷”指引：一张小卡片依次演示点一下翻面、上左右下滑走，下面四块说明里正在演示的那块亮起 |
| `session.go` | 一轮刷完的总结（个数、用时、四种回答的比例，数字滚动出来），和“复习收藏的词”：打乱顺序过一遍，记得的移出、忘了的放回最后，不改变复习计划 |
| `ui.go` `app.go` `style.go` | 刷卡页、状态、配色和动效（照 Articles 阅读应用的样子）：卡片依次升起、下一张从后面迎上来、翻面时答案滑入、柱子从底线长出来、数字滚动；手机上答题、切换、收藏都有轻微震动 |
| `tools/gen_fixtures.py` | 用 Anki 自带的 Python 库生成测试用的 `.apkg`（见文件头注释） |

用真实牌组测试：

```sh
ANKI_PACKAGE=/path/to/deck.apkg go test ./internal/anki -run TestRealPackage -v
```
