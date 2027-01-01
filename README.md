<img src="assets/icon.svg" width="120" alt="doorlet icon: a speech bubble with an open door in it">

# doorlet

[繁體中文](README.zh-TW.md)

Let your AI debug a computer for a while, **without signing in to anything there**. One command, no account, no administrator rights. Close it and the connection is gone. Windows, macOS and Linux.

> **Early version.** It was reviewed by AI only, not by a professional security audit. **Once paired, the AI can do anything that you can do in that terminal.** On a computer of your company or school, ask for permission first. If a security system blocks doorlet, do not work around it.

> **Is a person asking you for the code, or telling you a number, by phone or in a chat? Stop.** That person, not your AI, would get into your computer. The code is only for your own AI, and the number only comes from your own chat with it.

## Use

<img src="assets/demo.en.gif" alt="The five steps: run one line on the computer, give the text on the screen to your AI, type the 6-digit number that the AI tells you, watch the AI find and fix the problem, press Ctrl+C to end the connection.">

*A real session, replayed without the waiting and with the screen texts of v0.6.0. The address, code, number and computer name are changed.*

On the computer that needs help, open a terminal and go to the folder you want to work in.

**Windows** (the same line in cmd, PowerShell and Git Bash)

```powershell
powershell -c "irm https://github.com/Ifitpossible/doorlet/releases/latest/download/run.ps1 | iex"
```

**macOS / Linux**

```sh
curl -fsSL https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh | sh
```

**Would you rather be careful first?**

- **Only let the AI look.** With `--read-only` it can read this folder, but it cannot run or change anything:

  ```powershell
  powershell -c "& ([scriptblock]::Create((irm https://github.com/Ifitpossible/doorlet/releases/latest/download/run.ps1))) --read-only"
  ```

  ```sh
  curl -fsSL https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh | sh -s -- --read-only
  ```

- **Do not run a script from the internet.** Download the program for your system and `SHA256SUMS` from [Releases](https://github.com/Ifitpossible/doorlet/releases), compare the checksum, and run it. You can also [verify where it was built, or build it yourself](#verify-and-build).
- **See first [what it does on your computer](#what-it-does-on-your-computer)**, and [how it protects you](#how-it-protects-you).

Then:

1. The screen shows a sentence for your AI, a `URL` and a `CODE`. Type them into your chat, or send a photo, and say what you need help with. **A photo of the code is as good as the code: do not let others see it.**
2. The AI tells you a **6-digit number in your own chat with it**. Type it on the computer. Before that, the AI can do nothing. Only type a number that you see in your own chat.
   - If the computer asks for a number but your AI says that pairing was refused, **somebody else used the code first**. Press `Ctrl+C` and start again.
3. Every command the AI runs is shown in full on the screen. Press `Ctrl+C` at any time to disconnect; commands that are still running end too.

### Two or more computers in one chat

Two computers cannot reach each other? Let one AI look at both sides at once.

1. Start doorlet on each computer. Give all the texts to the same chat, and **say which text is from which computer**.
2. The AI gives you one number for each. Type each number on its own computer. A number typed on the wrong one is refused; after three wrong numbers that session ends.
3. `Ctrl+C` ends only the computer on which you press it.

Your AI can now run commands on all of them, so connect only what it needs. With an [MCP connector](#with-an-mcp-connector) each computer needs a connector of its own; we have not tested two at once.

### Tell us

**Did it work, or did you get stuck?** [Please say so here](https://github.com/Ifitpossible/doorlet/issues/new?template=feedback.yml); one sentence is enough. doorlet sends nothing back, so nobody knows unless you tell. It needs a GitHub account, and everybody can read it: leave out the `URL` and the `CODE`.

### Which AIs work

The AI must be able to run commands of its own and reach the internet. It needs nothing but `curl`: the `URL` itself opens with instructions for the AI. Some AIs that cannot run commands can use an [MCP connector](#with-an-mcp-connector) instead.

| AI | Runs | Sign-in | Tested from 2026-12-29 to 31 |
|---|---|---|---|
| ChatGPT, ordinary chat | Cloud | Yes | Works |
| Claude, ordinary chat | Cloud | Yes | Works. Its settings must allow the [address of the tunnel](#tunnel-services), usually `*.free.pinggy.net`: see **Allow network egress** under Settings → Capabilities ([help](https://support.claude.com/en/articles/12111783-create-and-edit-files-with-claude)). By default it only reaches package managers. An [MCP connector](#with-an-mcp-connector) works too |
| Manus | Cloud | Yes | Works |
| Meta Muse | Cloud | Yes | Works |
| Gemini, task mode | Cloud | Yes | Partly: it pairs and runs commands. If it cannot connect, turn on [Network access for remote computer](https://support.google.com/gemini/answer/18789153) in its Task settings. Gemini asks you to allow each step, and may refuse some by itself |
| ChatGPT without signing in | Cloud | No | Does not work: it can search and look up web pages, but has no tool to run commands |
| Gemini, ordinary chat | Cloud | Yes | Works, but only with an [MCP connector](#with-an-mcp-connector), which you can add only in the web app on a computer. It cannot run commands of its own |
| opencode with its free models | Local | **No** | Works, but free use is limited |
| Antigravity CLI, Codex CLI | Local | Yes | Work; tested on one computer, without a tunnel |

- **Cloud**: you chat in a browser or an app, and the AI connects from a computer of its own. A phone is enough for you; for an MCP connector you may need a computer of your own to add it.
- **Local**: the AI tool is installed on **your own computer**. doorlet is the bridge that lets it work on **the other computer**, the one that needs help. Good when you would rather not sign in or install an AI there.

```
your AI (signed in, on your side) → tunnel service → doorlet (computer that needs help)
```

**Your AI is not in the table? Try it.** In theory, anything that can run `curl` and reach the `URL` can use doorlet. More AIs, free and paid: **[the full list](docs/AIs.md)**. If you are not sure, just ask your AI to try. If it says that it is connected but the computer never asked you for a number, it made that up.

### Without `curl`

| Your AI | What to do instead |
|---|---|
| Can run commands and reach the internet, but has no `curl` | Send [the same requests](#requests-without-curl) with Python, Node, `wget` or PowerShell; all four were tested through a tunnel |
| Cannot run commands, but lets you add an MCP connector of your own | [Add the `MCP` address on the screen as a connector](#with-an-mcp-connector), without sign-in |
| Can only chat, also without signing in | No doorlet: you carry the text. Paste the AI's commands into the terminal, and give it the output, as text or as a photo. Slower, but any AI will do |

#### With an MCP connector

1. In the settings of your AI, add a connector of your own. Put in the `MCP` address from the screen and choose "no sign-in". Do this on your own device, not on the computer that needs help.
2. In a new chat, turn this connector on (Claude: **+** → Connectors; Gemini: type `@` and choose it). Say what you need help with and give the AI the `CODE`. It tells you the 6-digit number; type it on the computer, as always.
3. **Remove the connector afterwards.** The address works only for this session, and later it may belong to somebody else.

| AI | Where to add it | Good to know |
|---|---|---|
| Gemini, ordinary chat (tested) | [gemini.google.com](https://gemini.google.com) on a computer: Settings → Connected Apps (sometimes inside Personal Intelligence) → **Add a custom app**, under Custom apps. Not possible in the mobile app | It asks you to allow commands, maybe every time. What the [official help](https://support.google.com/gemini/answer/17209137?hl=en) asks for: 18 or over, in the US, a personal account (not from work or school), in English, and History turned on. If you do not find the option, check these first |
| Claude, ordinary chat (tested) | [Connectors page](https://claude.ai/customize/connectors): Add → **Add custom connector** | It shows a warning when you add one: first check that the address is the one on the screen. In our test it did not ask again before commands. [The Free plan allows one](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp); in Team and Enterprise only an Owner can add one |

Other AIs: [the full list](docs/AIs.md#cloud-with-an-mcp-connector). These two chats were tested through pinggy.io. If doorlet uses another [tunnel service](#tunnel-services) and the connector cannot be added, start doorlet again with `--via localhost.run`, which has no warning page.

The address is new each time, so you must do this each time. The code works for 5 minutes only: open the settings of your AI before you start doorlet. If the address changes in between, remove the old connector, add the new address, and go on **in the same chat**; you need no new code.

Do not let an AI put the code or a command into a web address: addresses stay in logs, and opening one again may run the command twice.

### When you do not need doorlet

- **You do not mind signing in to your AI on that computer.** Then use a tool such as Claude Code or Codex CLI right there, with nothing in between.
- **You do not want to sign in, but you do not mind installing an AI tool there.** The free models of [opencode](https://opencode.ai/) need no account, so it can debug that computer directly. It is the closest alternative to doorlet:

| | doorlet | opencode, directly on that computer |
|---|---|---|
| Sign-in | None on that computer; most AIs need one on your side | None at all |
| Which AI | The one you already use | The free models it offers at the time; they change often |
| Limits | Those of your AI plan | Free, but limited: on one computer everything went through; on another we tried six models, and all of them refused our first question because the free use was spent |
| To start | One command, then a 6-digit number | [Install it](https://opencode.ai/docs/) and choose a model. One command on macOS and Linux; on Windows with npm, or download the program yourself |
| To remove | [Delete one cache folder](#remove-it) | `opencode uninstall`; you [delete the sessions and settings yourself](https://opencode.ai/docs/cli/) |
| Who sees the content | The tunnel service and your AI | The provider of the model, without a tunnel; some [use it to improve the model](https://opencode.ai/docs/zen/) |

If you already have an AI that you like, use doorlet. If you have no AI account at all, or do not want a tunnel, try opencode first.

### Which computers work

| | Needs |
|---|---|
| Windows | Windows 10 or Server 2016 and later, on Intel, AMD or ARM. In cmd, PowerShell 5.1 or 7, or Git Bash; not in PowerShell ISE |
| macOS | macOS 13 and later, on Apple or Intel chips; the built-in Terminal is fine |
| Linux | Kernel 3.2 and later, on x86 or ARM, with `curl` or `wget`. Without `curl`: `wget -qO- https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh \| sh` |

Checked in these terminals, from typing the line to `Ctrl+C`: cmd, PowerShell 5.1 and 7 and Git Bash on Windows, zsh on macOS, and bash, zsh, fish, dash and tmux on Linux. Each time you are back in your own terminal afterwards.

Checked by a program, from the download to the end of a session: Windows Server 2022 and 2025, Windows 11 on ARM, macOS 15 and 26, Ubuntu 22.04 and 24.04. The same without the tunnel: 17 more Linux versions in containers, from CentOS 7 and Alpine to Ubuntu 26.04. Used by people so far: Windows 11 only.

It does not work on phones and tablets, in WSL 1, on networks that only let you out through a web proxy or that block all these [services](#tunnel-services), and where only signed or approved programs may run.

### The computer has no internet

doorlet needs internet on that computer, and your phone can share its own. You can chat with your AI on the same phone. The download is about 12 MB. We have not tested this with doorlet yet.

**Is it offline on purpose,** for example because it controls a machine or holds confidential data? Then do not connect it without permission. If its rules allow it, you can still show the AI photos of the screen and type the commands yourself. Never photograph confidential data.

**Does it have Wi-Fi hardware,** like almost every laptop? Then just join your phone's Wi-Fi hotspot: no cable, no phone driver. The rest is for computers where that is not possible.

| Your phone, connected by USB | Windows | macOS | Linux |
|---|---|---|---|
| **Android**: turn on USB tethering | Usually works at once | Only some phones, reportedly Pixel 6 and later; Google says that Macs are not supported | Usually works at once |
| **iPhone**: tap Trust, then turn on Personal Hotspot → Allow Others to Join | Needs Apple's driver, see below | Works without extra software | Needs `usbmuxd`, which Ubuntu normally has. Without it, put an Android phone in between (way 2 below) |

**Linux without a desktop,** such as a server, may not ask the phone for an address. Find the new connection with `ip -br link`, such as `usb0` or `enx…`, then run `sudo dhcpcd NAME` (Ubuntu 22.04 and Debian 12: `sudo dhclient NAME`).

**An iPhone, and Windows without Apple's driver?** Windows has none of its own. Try these in this order:

1. **Bluetooth.** This needs Bluetooth on the computer, but no Apple software. On the iPhone, turn on Allow Others to Join, then open the Bluetooth settings and stay there. Pair it with the computer. In Windows 11, go to Settings → Bluetooth & devices → Devices, open your iPhone, and choose **Join** next to Personal Area Network (PAN), then **Connect** with Access Point selected. Help from [Apple](https://support.apple.com/en-us/111785) and [Microsoft](https://support.microsoft.com/en-us/windows/connect-to-a-bluetooth-network-in-windows-0d371763-6297-4eef-9d39-f8c469d181c2). It is slow, about 1 to 2 Mbps: the download takes a minute or two, and commands are only text.
2. **An Android phone in between,** even an old one without a SIM card. Connect it to the iPhone's hotspot by Wi-Fi, and to the computer by USB with USB tethering on. Some phones refuse this.
3. **A network cable** from the computer to a router, if there is one.
4. **The drivers on a USB stick.** This takes more steps and an administrator. We have not tried it with an iPhone, and newer models may not work. On the iPhone, save three files to the stick with the Files app: [iTunes for Windows](https://www.apple.com/itunes/download/win64) (200 MB, for 64-bit Intel or AMD), and from Microsoft's server Apple's [USB driver](https://catalog.s.download.windowsupdate.com/d/msdownload/update/driver/drvs/2020/11/01d96dfd-2f6f-46f7-8bc3-fd82088996d2_a31ff7000e504855b3fa124bf27b3fe5bc4d0893.cab) as `usb.cab` and [USB network driver](https://catalog.s.download.windowsupdate.com/c/msdownload/update/driver/drvs/2017/11/netaapl_7503681835e08ce761c52858949731761e1fa5a1.cab) as `net.cab`. iTunes alone is not enough: its installer does not contain these two. On the computer, install iTunes. Then open PowerShell as administrator, go to the stick, and run:

   ```powershell
   mkdir C:\iphone-usb
   expand -F:* usb.cab C:\iphone-usb
   expand -F:* net.cab C:\iphone-usb
   pnputil /add-driver C:\iphone-usb\*.inf /install
   ```

   Connect the iPhone again and tap Trust.

An Ethernet adapter on the iPhone does not help: as far as we could find, an iPhone does not share its internet that way.

### Options

| | |
|---|---|
| `--read-only` | The AI can only read this folder, and cannot run commands |
| `--minutes 30` | How long the connection may last after pairing; 60 if not given |
| `--via tunnl` | Use only this [tunnel service](#tunnel-services). Without `--via`, doorlet takes the first one that works |
| `FOLDER` | Comes last; the current folder if not given |

With options:

```sh
curl -fsSL https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh | sh -s -- --read-only ~/Documents/demo
```

```powershell
powershell -c "& ([scriptblock]::Create((irm https://github.com/Ifitpossible/doorlet/releases/latest/download/run.ps1))) --read-only C:\demo"
```

### Tunnel services

A tunnel service gives your computer a public address for a while, so that the AI can reach it. None of these needs an account, and only Cloudflare needs a download. **doorlet tries the first four in this order**, and the screen shows which one carries the traffic. If a tunnel breaks, it first tries the same service again for a minute, then the others. You then give your AI the new address on the screen; it needs no new code.

| `--via` | Service | Port | Good to know |
|---|---|---|---|
| `pinggy` | [pinggy.io](https://pinggy.io/) | 443 | New address after 60 minutes |
| `tunnl` | [tunnl.gg](https://tunnl.gg/) | 22 | Up to 24 hours, or 2 hours without traffic |
| `localhost.run` | [localhost.run](https://localhost.run/) | 22 | Changes the address now and then; in our tests after 1 to 20 minutes |
| `serveo` | [serveo.net](https://serveo.net/) | 443 | New address **every 10 minutes** |
| `srv.us` | [srv.us](https://srv.us/) | 22 | Only if you ask for it: it does not publish the key that proves its identity |
| `cloudflare` | [Cloudflare](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/trycloudflare/) | 7844 | Only if you ask for it: it downloads `cloudflared` (about 50 MB) after you agree. At the moment (2026-12-30) you may wait 10 minutes until a new address works, also after a break ([Cloudflare is working on it](https://github.com/cloudflare/cloudflared/issues/1835)); the code appears after that |

An AI that may only open certain sites must be allowed to reach the one in use: `*.free.pinggy.net`, `*.tunnl.gg`, `*.lhr.life` or `*.serveousercontent.com`.

**Your AI cannot open the address?** Press `Ctrl+C` and start again with another service, for example `--via tunnl`.

Not included: localtunnel, because the way from your computer to its server is not encrypted, and tunnelmole, because it needs its own protocol on an unusual port.

## What it does on your computer

| | |
|---|---|
| Connects to | `github.com` (only to download), the [tunnel services](#tunnel-services), one after another until one works, and its own new public address, up to four times for each tunnel, to see whether it works. With `--via cloudflare` also `cloudflare-dns.com`, to see whether the new address is published. doorlet itself has no telemetry |
| Writes | `doorlet` (and `cloudflared`) in its cache folder. Beyond that, only the AI's commands change files |
| Runs | The commands that the AI asks for: in the built-in PowerShell 5.1 on Windows, in `bash` (or else `sh`) on macOS and Linux |
| Never | Starts with the computer, asks for administrator rights or updates itself |

The cache folder is `~/.cache/doorlet` (or under `XDG_CACHE_HOME`), and `%LOCALAPPDATA%\doorlet` on Windows. Delete it and doorlet is gone.

Environment variables: `DOORLET_CACHE` moves the cache, `DOORLET_BASE` changes where the launcher downloads from (the checksum must still match), and `DOORLET_SESSION` moves the token file on the AI's side.

### Remove it

doorlet installs nothing and changes no settings: no `PATH`, no registry, no service, no autostart, no firewall rule. So there is nothing to set back. After the session has ended, delete the cache folder, by hand or with one line (another folder if you set `DOORLET_CACHE` or `XDG_CACHE_HOME`):

```powershell
Remove-Item -Recurse "$env:LOCALAPPDATA\doorlet"
```

In cmd:

```bat
rmdir /s "%LOCALAPPDATA%\doorlet"
```

```sh
rm -r ~/.cache/doorlet
```

**What the AI changed stays.** If it should be undone, ask the AI before you disconnect. The list of its commands is on the screen.

## How it protects you

**Who can connect**

- The program listens on `127.0.0.1` only, but the tunnel makes it **reachable from the internet**. The real protection is these two gates.
- Gate one: a random code of about 137 bits. It works once and expires after 5 minutes.
- Gate two: a 6-digit number that the AI makes and you type. The computer never shows that number, nor any text from the other side before you typed it, so somebody who photographed your code cannot use the screen to trick you. Three wrong numbers end the session.
- It disconnects when the time is up or when nobody can type on the computer. Time during which the computer sleeps counts too.
- If the tunnel breaks, a new one opens and the screen shows the new address, and who carries the traffic now. An AI that is already paired goes on there without pairing again. If no service works any more, the session ends after 3 to 5 minutes (with `--via cloudflare` it can take longer).

**What a paired AI can do**

- By default, **whatever you can do**: read, change and delete any file of your account, and reach your internal network. There is no list of forbidden commands, because such a list stops nobody and only looks safe.
- Started as administrator (root), it gives the AI those rights too, and the screen says so. Avoid that unless you need it.
- Commands get no keyboard input, so they cannot answer a password prompt for you.
- Disconnecting ends all running commands. Programs that detach on purpose, such as an installed service, are an exception. Those started with `sudo` may be impossible to end; you then see a warning.
- While you select text in a Windows console, the screen pauses. New commands wait until you press `Esc`, and are refused after about 20 seconds. The time limit still holds.
- `--read-only` can only list, read and search the text files of one folder. It refuses symbolic links, home and system folders, and files whose names look like passwords or keys (the list is in `folder.go`; **best effort, not a guarantee**).

**Which programs run**

- The launcher carries a version and its checksums, and runs only that version. The version and checksums of `cloudflared` and the host keys of the other tunnel services are fixed in the program.
- A `cloudflared` that you installed yourself is used as it is, without a check.
- Besides the Go standard library, it uses only `golang.org/x/crypto` and `golang.org/x/sys`, both maintained by the Go team.

## What it cannot protect you from

- **The tunnel service can see the traffic, and could misuse the connection.** HTTPS ends at the service in use, so it could technically take the token, and by default that means running commands. To trust one service only, name it with `--via`. If a computer must not depend on any of them, do not use doorlet there.
- **What the AI reads may mislead it.** Text hidden in a log, a web page or source code may make it run commands that you did not ask for. Watch the screen, and press `Ctrl+C` if something looks wrong.
- **What the AI reads becomes part of the chat**, and is kept by that AI service.
- **A break-in at the publisher's GitHub account.** The launcher, the checksums and the programs all come from there.
- **Malware that is already on the computer**, or somebody who can act as your user.
- **Somebody who talks you into it**, such as a caller who claims to be support. If you give a person the code and type the number they tell you, they are in.
- The programs are not signed for Windows or macOS, so the system may warn you.
- If doorlet is killed by force on macOS or Linux (`kill -9`), running commands may stay. Windows ends them.
- Whoever knows the address can send many requests and slow the connection down.
- An address from pinggy.io or serveo.net contains your **public IP address**, visible to everyone who gets it.
- Anonymous tunnels come without any promise. They end after a while, and then you get a new address. If the service gave the old address to somebody else while the AI still sends requests there, that person would get the token, but would also need the new address to use it. The terms of the service apply.

## On the AI's side

`curl` is enough, and the `URL` explains how (the text is `guide` in `server.go`). The same program also works, and keeps the token in a private file without showing it:

```sh
echo 'XXXX-XXXX-…' | doorlet pair https://xxxx.free.pinggy.net   # prints the 6 digits for the person to type
doorlet call run_command 'uname -a'
doorlet call run_command - < script.sh
doorlet call command_output 3   # a command that takes over 15 seconds (over 3 with serveo) gets an id; without one, lists all
doorlet call stop_command 3
doorlet moved https://yyyy.free.pinggy.net   # when the screen shows a new address
doorlet forget                  # deletes the token
```

With `--read-only`, the tools are `list_files`, `read_file` and `search_text`.

`/mcp` is an MCP endpoint (Streamable HTTP, JSON replies only, no SSE). It takes the same Bearer token. Without that header, the client calls the tool `pair` with the code, and gives the `session` that it gets to every other tool. Before that, anybody can see the names of the tools, but nothing about the computer.

### Requests without curl

Anything that can send HTTPS requests will do:

```
POST URL/pair               {"code":"THE CODE","number":"6 random digits, made by a program"}   → {"token":"…"}
GET  URL/tools              lists what can be done
POST URL/tool/run_command   the body is the command itself
```

The last two need the header `Authorization: Bearer TOKEN`, and work only after the person has typed the 6 digits on the computer. PowerShell's `Invoke-RestMethod` is taken for a browser and gets a warning page instead. There, add one more header to all three: `X-Pinggy-No-Screen: true` for pinggy, `tunnl-skip-browser-warning: 1` for tunnl.gg, `serveo-skip-browser-warning: true` for serveo.

## Verify and build

Releases are built from `main` by public GitHub Actions, with a proof of origin:

```sh
gh attestation verify doorlet-linux-amd64 --repo Ifitpossible/doorlet
```

Built with the Go version in `go.mod`, the same source gives the same checksums:

```sh
VERSION=v0.6.1 ./build.sh
```

Tests: `go test ./...`. Through the real network: `go test -tags tunnel -run TestReal -v .`

Security problems: see [SECURITY.md](SECURITY.md). License: [MIT](LICENSE).
