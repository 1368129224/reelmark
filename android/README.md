# Reelmark Android (MVP)

独立原生 Android 客户端，基于 Kotlin + Jetpack Compose + Media3 (ExoPlayer) + OkHttp/Retrofit，通过 `/api/v1/*` 与 Bearer Token 直接对接 Reelmark 后端。

## MVP 功能

- **服务器连接与登录**：支持自定义服务器地址（局域网 HTTP / 公网 HTTPS）、连通性测试（`GET /api/v1/info`）与 30 天 Bearer Token 登录持久化。
- **片库浏览**：源切换、目录层级浏览与面包屑、关键字搜索、状态筛选（全部 / 未看 / 已看 / 未评 / 已评）、一键「刷片」。
- **全屏竖滑播放 & 快速打分**：
  - **上滑**：播放下一个视频
  - **下滑**：播放上一个视频
  - **右侧快捷键**：上一个 ▲ / 下一个 ▼ / 已看切换 / 分类名称编辑 / 「打分后自动切下一条」开关
  - **底部快速打分条**：1~5 星大热区一键打分（再次点击当前星级清零）；打 1~5 星自动持久化分类/标题并标记已看
  - **原生硬解**：Media3 ExoPlayer + `OkHttpDataSource` 携带 Bearer Token 流式播放，支持 Range 拖动、续播、倍速（`0.75x ~ 2.0x`）、单视频循环与原生比例自适应显示

## 构建与安装

需要 JDK 17 与 Android SDK（API 34）：

```bash
cd android
./gradlew testDebugUnitTest assembleDebug
```

产物路径：`android/app/build/outputs/apk/debug/app-debug.apk`。

通过 ADB 安装到手机：

```bash
adb install -r app/build/outputs/apk/debug/app-debug.apk
```
