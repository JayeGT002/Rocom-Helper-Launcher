# Rocom Helper Launcher

[Rocom Helper](https://github.com/h3110w0r1d-y/rocom-helper) 的桌面启动器，自动检测版本、下载更新并启动。

## 功能

- 启动时自动检测 GitHub 连通性与最新版本
- 本地版本与远程版本对比，自动切换可用下载源并校验文件
- 支持自定义游戏 / WeGame 路径，一键启动
- 在独立窗口打开 Rocom Helper 的本地网页面板
- 确认后重新下载，下载成功后替换旧文件
- 版本刷新按钮，无需重启即可重新检测

## Helper 面板

启动 Rocom Helper 并启用网页面板后，在启动器中点击「打开 Helper 面板」，即可在独立窗口访问 `http://localhost:4939/`。

Helper 面板打开时会在屏幕右下角显示置顶的 S5 提醒胶囊。胶囊跟随面板当前账号，识别到盒子时会展开，在精灵名称旁显示属性、血脉和特殊标识，并用精灵头像替换 S5 图标。成功捕捉时会短暂保留头像。Helper 已启用性格显示时，结果里也会显示性格名称和属性加减。

在 Helper 网页顶栏打开「增强」，可以显示或隐藏 S5 提醒，也可以通过「调整位置」拖动胶囊。靠近屏幕工作区边缘时会吸附，贴在顶部的胶囊会向下展开。选择「完成」后会恢复鼠标穿透，并记住位置。「恢复默认」可把胶囊移回屏幕右下角。关闭面板时，胶囊随面板关闭。

## 技术栈

- **[MyGo](https://mygo.run/zh/docs) + Go** — Windows 桌面窗口和后端
- **Vue 3 + Vite** — 前端界面

## 开发与构建

需要 Windows、WebView2 Runtime、Go 1.27.3 或更新版本，以及 Node.js 18 或更新版本。

```bash
npm ci
npm run dev
npm run build
```

`npm run dev` 启动桌面开发窗口。`npm run build` 在 `build/windows-amd64/` 生成 EXE 与 NSIS 安装包。只需便携版时，运行 `npm run build -- -skip-installer`。

启动器沿用旧版的 `%APPDATA%\com.rocom.helper-launcher\settings.json`，以及设置中指定的 `RocomHelper` 安装子目录。

## 许可证

[MIT](LICENSE)
