# Flick（刷词）

像刷短视频一样背 Anki 牌组：一张卡片一张滑过去，往哪边滑就是哪个答案。

用 [MyGo](https://github.com/egoist/mygo) 写成，同一份代码能编译到桌面、浏览器和安卓。

## 运行

```sh
go tool mygo dev         # 桌面版，改代码会自动重载
go tool mygo dev -web    # 浏览器版
go test ./...            # 测试
```

## 安卓安装包

需要 JDK 17 和 Android SDK。`go tool mygo doctor` 会告诉你缺什么。

```sh
go tool mygo build -platform android/arm64   # 生成 build/android/ 下的 .apk 和 .aab
```

`.mygo/android/gradlew.bat` 是手写的，MyGo 生成的项目里没有它。删掉 `.mygo` 后要放回去。

## 目录

- `*.go`：界面（首页、学习、词库、统计、设置）
- `internal/library`：调度（FSRS-6、SM-2、艾宾浩斯、莱特纳、固定间隔）、导入、统计
- `internal/anki`：读取 .apkg 和 .colpkg
- `internal/cardview`：渲染卡片
- `assets`、`resources`：字体、图标、应用图标
