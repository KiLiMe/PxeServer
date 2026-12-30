//go:build vivahead

// 只在 -tags vivahead 的调试构建里编进来：进程带 VIVA_HEADLESS 时改为服务
// headless 行协议（截图、布局检查），发布构建不含这个文件、也不含 headless 代码。
// 用法见 docs/dev-release.md 的「界面截图与布局自检」。
package main

import _ "github.com/vivaui/viva/headless/auto"
