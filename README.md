# MTProto Proxy Pro

**Free Telegram proxies that last.** Each one has brought back a real answer from Telegram, three times in a row. Every Monday the whole list is tested again.

### [Open the list](https://zakky8.github.io/mtproto-proxy-pro/)

[![Telegram proxies that last](internal/site/static/share.jpg)](https://zakky8.github.io/mtproto-proxy-pro/)

[![Working proxies](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fzakky8.github.io%2Fmtproto-proxy-pro%2Fproxies.json&query=%24.count&label=working%20proxies&color=ffc53d)](https://zakky8.github.io/mtproto-proxy-pro/)
[![Tested](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fzakky8.github.io%2Fmtproto-proxy-pro%2Fproxies.json&query=%24.generated_at_utc&label=tested&color=555)](https://zakky8.github.io/mtproto-proxy-pro/)

English | [فارسی](README_FA.md) | [Русский](README_RU.md) | [中文](README_CN.md)

## Use it

Open the website on the device that has Telegram and press **Open in Telegram**. In a country that blocks Telegram, choose your country first. Then the proxies come first that were open from inside your country, followed by those that stand in it and those that are hard to recognise.

There are also plain files, for chats and programs:

| File | Content |
|---|---|
| [`all_proxies.txt`](https://zakky8.github.io/mtproto-proxy-pro/all_proxies.txt) | All proxies, one link per line. Those most likely to last come first. |
| [`censorship_resistant.txt`](https://zakky8.github.io/mtproto-proxy-pro/censorship_resistant.txt) | Only those for countries that block Telegram: disguised as a website on port 443, or open from inside such a country. |
| `by_country/DE.txt` and so on | One file for each country in which the servers stand. |
| [`sorted_by_latency.txt`](https://zakky8.github.io/mtproto-proxy-pro/sorted_by_latency.txt) | A table, the fastest first. |
| [`proxies.json`](https://zakky8.github.io/mtproto-proxy-pro/proxies.json) | Everything, with all test data. |

## How a proxy gets onto the list

1. **Collect.** The program reads four public lists and adds every proxy that has worked in the last two months. That makes about 1,000 candidates.
2. **Ask Telegram.** It connects the way a Telegram app does, with plain, `dd` and FakeTLS secrets, and sends the first question of Telegram's protocol (`req_pq_multi`). The answer (`resPQ`) must carry our own random number. An open port or an ordinary website cannot give it. Entries that are the same proxy under another name are joined.
3. **Ask again.** Two more rounds follow, five minutes apart. A proxy that fails once is off this week's list.
4. **Try from inside.** Computers in Iran and Russia, from [check-host.net](https://check-host.net), try to open the port of 40 proxies: in turn one that is well disguised and one that stands in such a country itself. This shows that the port is open from there. It does not show that Telegram works there.
5. **Estimate its life**, from 0 to 100 points:

| Points | For |
|---|---|
| up to 40 | the weeks in a row in which it worked, all points after eight weeks |
| up to 30 | the share of passed tests, where few tests count less than many |
| up to 20 | how hard it is to recognise: FakeTLS on port 443 gets 20, FakeTLS on another port 12, `dd` 6 |
| up to 10 | an open port from inside one (5) or two (10) countries that block Telegram |

The countries under "Where are you?" come from [OONI](https://ooni.org). They are those in which more than half of its Telegram tests failed in the last 30 days.

## What you should know

- Strangers run these proxies, not this project. Do not use one where that would put you at risk. A server in your own country is often easier to reach, but also easier for your state to watch.
- Telegram encrypts your messages, so a proxy cannot read them. Its operator can see your IP address and when you use Telegram, and can show you a sponsored channel.
- There is no guarantee. A proxy can stop at any time. If one does not connect, take the next one.
- The answer times are measured from GitHub's computers. They differ where you are.

## Run your own list

You need [Go](https://go.dev) 1.26 or newer and nothing else.

```bash
git clone https://github.com/zakky8/mtproto-proxy-pro
cd mtproto-proxy-pro
go test ./...
go run ./cmd/tgproxy -limit 100 -rounds 1 -reach 0   # a quick look: the site is in public/
go run ./cmd/tgproxy -h                              # all options
```

To publish your own list, fork this repository, choose "GitHub Actions" under Settings, Pages, change [`sources.txt`](sources.txt), and start the workflow "Proxy list".

## Requests

Proxies and lists from others are not added here. Please run your own list instead, as shown above. Reports of faults are welcome.

## Licence

[MIT](LICENSE). Country data: [DB-IP](https://db-ip.com), CC BY 4.0. Data on blocks: [OONI](https://ooni.org).

Made by ZAKKY, [teamzakky.com](https://teamzakky.com/mtproto-proxy-pro).
