# MTProto Proxy Pro

**长期稳定的 Telegram 代理。** 每一个都连续三次返回了 Telegram 的真实响应。预计最稳定的排在最前面。每周一都会重新测试整个列表。

### [打开列表](https://zakky8.github.io/mtproto-proxy-pro/zh/)

[![长期稳定的 Telegram 代理](internal/site/static/share.jpg)](https://zakky8.github.io/mtproto-proxy-pro/zh/)

[English](README.md) | [فارسی](README_FA.md) | [Русский](README_RU.md) | 中文

## 代理是怎样测试的？

1. 程序像 Telegram 应用一样连接代理。
2. 它通过代理向 Telegram 服务器提一个问题，并检查回答。只是开放的端口或普通网站给不出这样的回答。
3. 每隔五分钟再问一次，共再问两次。只要有一次没有回答，就会从列表中移除。
4. 位于伊朗和俄罗斯境内的计算机还会尝试连接其中一部分代理的端口。这并不能说明 Telegram 在当地可用。

每周一都会在 GitHub 的计算机上重新进行一遍。“预计稳定性”是根据以往测试结果以及代理被识别的难度得出的估计。在您那里，响应时间会有所不同。

## 这些代理安全吗？

Telegram 会加密您的消息，代理无法读取。但代理的运营者能看到您的 IP 地址和您使用 Telegram 的时间，还可以向您显示一个推广频道。

这些代理由陌生人运营，不属于本项目。如果使用代理会给您带来危险，请不要使用。位于您本国的服务器往往更容易连接，但也更容易被当局监视。

## 连不上怎么办？

换下一个。如果您所在的国家封锁了 Telegram，请先在页面顶部选择国家。这样，曾从您所在国家境内连通的代理会排在最前面，其次是位于该国的代理和难以被识别的代理。

## 供程序使用的文件

- [全部代理，每行一个链接](https://zakky8.github.io/mtproto-proxy-pro/all_proxies.txt)
- [适用于封锁 Telegram 的国家](https://zakky8.github.io/mtproto-proxy-pro/censorship_resistant.txt)
- [包含全部测试数据（JSON）](https://zakky8.github.io/mtproto-proxy-pro/proxies.json)

## 请求

这里不添加他人的代理或列表。[英文 README](README.md#run-your-own-list) 说明了如何运行您自己的列表。

## 许可证

[MIT](LICENSE)。国家/地区数据：DB-IP，CC BY 4.0。封锁数据：OONI。

[作者：ZAKKY](https://teamzakky.com/mtproto-proxy-pro)
