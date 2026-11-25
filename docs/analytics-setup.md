# 官网访问统计

muse-tv 官网使用 Core 统一统计，只在正式 HTTPS 域名 museav-ai.github.io 记录匿名 page.view。汇总在博客的产品使用看板查看。

不采集用户标识、页面路径、查询参数、标题或创作内容；请求不携带凭据，三秒超时且失败不影响页面。浏览器 DNT 开启时不发送。可在官网浏览器控制台执行 localStorage.setItem('muse-tv-analytics', 'off') 后刷新退出统计，删除该键即可恢复。

CLI 和本地桌面应用不启用统计。
