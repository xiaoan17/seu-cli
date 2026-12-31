# Linux 原生 WebView

使用本仓库的 Go 1.27.3 模块构建。独立二进制启动时不需要 Node.js。网页业务需要正在运行的桌面会话、GTK 4 和 WebKitGTK 6.0，以及 libsecret 和可用的 Secret Service。通过系统包管理器为当前发行版安装相应运行库，并在桌面用户会话中解锁凭据库。

```sh
seu-cli doctor
seu-cli campus calendar
seu-cli login
seu-cli session
```

检查 doctor 返回的 `webview_detected` 和 `display_configured`。后者仅代表配置了显示环境变量。校历能验证页面渲染和网络，不能验证账号或凭据库。登录由本人在本机原生窗口完成。纯 SSH 环境可运行 schema、list、catalog、公开通知和本地草稿。不要复制其他主机上的登录文件，也不要向服务器转发认证票据。
