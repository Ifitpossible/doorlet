<img src="assets/icon.svg" width="120" alt="doorlet 圖示：聊天泡泡裡有一扇打開的門">

# doorlet

[English](README.md)

在一台**沒有登入 AI 帳號**的電腦上，用一行指令，讓你的 AI 暫時連進來幫忙除錯。關掉就斷線，不留帳號。

> **雛形。** 只經過 AI 審查，沒有經過專業的獨立安全稽核。**配對後，AI 能做你在那個終端機能做的任何事。** 公司或學校的電腦請先取得許可；如果被資安系統擋下，請不要繞過。

> **有人在電話或訊息裡向你要配對碼，或告訴你該輸入什麼數字？請停下來。** 那樣連進你電腦的會是他，不是你的 AI。配對碼只給你自己的 AI，數字也只會出現在你和它的對話裡。

## 使用

<img src="assets/demo.zh-TW.gif" alt="五個步驟：在電腦上執行一行指令、把畫面上的文字給你的 AI、輸入 AI 告訴你的 6 位數、看 AI 找出並修好問題、按 Ctrl+C 結束連線。">

*依一次真實的連線重播，省略等待時間，畫面文字是 v0.6.0 的；網址、配對碼、數字和電腦名稱都換過。*

在要除錯的電腦上打開終端機，切換到想處理的資料夾：

**Windows**（cmd、PowerShell、Git Bash 都用這一行）

```powershell
powershell -c "irm https://github.com/Ifitpossible/doorlet/releases/latest/download/run.ps1 | iex"
```

**macOS / Linux**

```sh
curl -fsSL https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh | sh
```

**想先保守一點？**

- **只讓 AI 看。** 加上 `--read-only`，它只能讀這個資料夾，不能執行指令，也不能改任何東西：

  ```powershell
  powershell -c "& ([scriptblock]::Create((irm https://github.com/Ifitpossible/doorlet/releases/latest/download/run.ps1))) --read-only"
  ```

  ```sh
  curl -fsSL https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh | sh -s -- --read-only
  ```

- **不直接執行網路上的指令檔。** 從 [Releases](https://github.com/Ifitpossible/doorlet/releases) 下載對應的執行檔與 `SHA256SUMS`，比對後直接執行；也可以[驗證檔案從哪裡來，或自己編譯](#驗證與編譯)。
- **先看[它會在你的電腦上做什麼](#它會在你的電腦上做什麼)**，以及[安全設計](#安全設計)。

接著：

1. 畫面出現一句給 AI 的話、`URL` 與 `CODE`。拍照或輸入給你的 AI，再說你想解決什麼問題。**照片等於配對碼，不要給其他人看到。**
2. AI 會在**你和它的對話裡**告訴你一組 **6 位數**，在電腦上輸入它，AI 才能動作。只輸入從對話裡看到的數字。
   - 電腦要你輸入數字，但 AI 說配對被拒絕，代表**有別人先用了配對碼**。按 `Ctrl+C` 重來。
3. AI 執行的每一個指令都會完整顯示在畫面上。按 `Ctrl+C` 隨時斷線，正在執行的指令也會一併結束。

### 一個聊天室接兩台以上的電腦

兩台電腦連不上彼此？讓同一個 AI 兩邊一起查。

1. 每台電腦各啟動一次 doorlet，把每一段文字都給同一個聊天室，並**說明哪一段是哪一台的**。
2. AI 會給每台一組數字，請輸入到各自的電腦。輸入到別台會被拒絕；錯三次，那一台的連線就結束。
3. 按 `Ctrl+C` 只會結束你按的那一台。

這時 AI 在每一台都能執行指令，所以只接需要的電腦。用 [MCP 連接器](#用-mcp-連接器)時，每台電腦要各加一個連接器；同時接兩台我們還沒測過。

### 告訴我們結果

**成功了，還是卡住了？** [請在這裡說一聲](https://github.com/Ifitpossible/doorlet/issues/new?template=feedback.zh-TW.yml)，一句話就夠。doorlet 不會回傳任何使用資料，你不說就沒有人知道。填寫需要 GitHub 帳號，而且所有人都看得到，請不要貼 `URL` 和 `CODE`。

### 哪些 AI 可以用

AI 要能自己執行指令並連上網路。它只需要 `curl`：打開那個 `URL` 就有給 AI 看的說明。不能執行指令的，有些可以改用 [MCP 連接器](#用-mcp-連接器)。

| AI | 在哪裡執行 | 登入 | 實測（2026-12-29 到 31） |
|---|---|---|---|
| ChatGPT 一般聊天 | 雲端 | 要 | 可以 |
| Claude 一般聊天 | 雲端 | 要 | 可以。設定裡要允許[通道的網址](#通道服務)，通常是 `*.free.pinggy.net`：Settings → Capabilities 的 **Allow network egress**（[說明](https://support.claude.com/en/articles/12111783-create-and-edit-files-with-claude)）。預設只能連到套件網站。也可以用 [MCP 連接器](#用-mcp-連接器) |
| Manus | 雲端 | 要 | 可以 |
| Meta Muse | 雲端 | 要 | 可以 |
| Gemini 任務模式 | 雲端 | 要 | 部分可以：能配對並執行指令。連不到時，請在 Task settings 開啟 [Network access for remote computer](https://support.google.com/gemini/answer/18789153)；Gemini 會要你逐步允許，也可能自己拒絕某些步驟 |
| ChatGPT 未登入 | 雲端 | 不用 | 不行：它能搜尋和查網頁，但沒有工具可以執行指令 |
| Gemini 一般聊天 | 雲端 | 要 | 可以，但要用 [MCP 連接器](#用-mcp-連接器)，而且只能在電腦的網頁版新增。它自己不能執行指令 |
| opencode，用它的免費模型 | 本地 | **不用** | 可以，但免費額度有限 |
| Antigravity CLI、Codex CLI | 本地 | 要 | 可以；在同一台電腦上測的，沒有經過通道 |

- **雲端**：你在瀏覽器或 App 裡聊天，AI 用它自己的雲端電腦連過來。你有手機就行；用 MCP 連接器時，可能要在你自己的電腦上新增。
- **本地**：AI 工具裝在**你自己的電腦**上，doorlet 當橋，讓它操作**另一台**需要除錯的電腦。適合不方便在那台電腦登入或安裝 AI 的時候。

```
你的 AI（在雲端或你自己的電腦，在那裡登入）→ 通道服務 → doorlet（在需要除錯的電腦，不必登入）
```

**表上沒有的也可以試。** 理論上，能執行 `curl` 並連到那個 `URL` 的都能用。更多 AI（免費或付費）：**[完整清單](docs/AIs.zh-TW.md)**。不確定時，直接請它試。如果它說連上了，你的電腦卻沒有要你輸入數字，那就是它編的。

### 沒有 `curl` 怎麼辦

| 你的 AI | 替代方案 |
|---|---|
| 能執行指令也能連網，只是沒有 `curl` | 用 Python、Node、`wget` 或 PowerShell 送出[一樣的請求](#沒有-curl-時的請求)，四種都經過通道測過 |
| 不能執行指令，但能加自訂的 MCP 連接器 | [把畫面上的 `MCP` 網址加成連接器](#用-mcp-連接器)，選不用登入 |
| 只能聊天，不登入的也算 | 不用 doorlet，由你轉貼：把 AI 給的指令貼到終端機，再把結果貼回去或拍照給它。比較慢，但任何 AI 都行 |

#### 用 MCP 連接器

1. 在 AI 的設定裡新增自訂連接器，填入畫面上的 `MCP` 網址，選「不用登入」。請在你自己的裝置上做，不是需要除錯的那台電腦。
2. 開新對話並啟用這個連接器（Claude：按 **+** → Connectors；Gemini：輸入 `@` 再選它），說你想解決什麼，再把 `CODE` 給 AI。它會告訴你 6 位數，照樣在電腦上輸入。
3. **用完請移除連接器。** 這個網址只在這次有效，之後可能變成別人的。

| AI | 在哪裡新增 | 注意 |
|---|---|---|
| Gemini 一般聊天（實測過） | 電腦上的 [gemini.google.com](https://gemini.google.com)：Settings → Connected Apps（有時在 Personal Intelligence 裡）→ Custom apps 的 **Add a custom app**。手機 App 不能新增 | 執行指令前會要你允許，可能每次都問。[官方說明](https://support.google.com/gemini/answer/17209137?hl=en)寫的條件：滿 18 歲、在美國、個人帳號（不是公司或學校的）、英文介面，而且要開啟 History（活動紀錄）。找不到這個選項時，先檢查這些 |
| Claude 一般聊天（實測過） | [連接器頁面](https://claude.ai/customize/connectors)：Add → **Add custom connector** | 新增時會顯示風險提示，請先確認網址和電腦畫面上的一樣。我們測試時，執行指令前沒有再問。[免費版只能加一個](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp)；Team 和 Enterprise 只有 Owner 能新增 |

其他 AI：[完整清單](docs/AIs.zh-TW.md#雲端用-mcp-連接器)。這兩種聊天是經過 pinggy.io 實測的。如果用的是別的[通道服務](#通道服務)，而連接器加不進去，請用 `--via localhost.run` 重新啟動 doorlet，它沒有警告頁。

網址每次都不同，所以每次都要重做。配對碼只有 5 分鐘，請先打開 AI 的設定畫面，再啟動 doorlet。中途換網址時，移除舊的連接器、加上新的網址，並**留在同一個對話**繼續，不需要新的配對碼。

請不要讓 AI 把配對碼或指令寫在網址裡：網址會留在各處的紀錄中，重複開啟時指令也可能執行兩次。

### 什麼時候不需要 doorlet

- **你願意在那台電腦登入 AI 帳號**：直接在那裡用 Claude Code、Codex CLI 這類工具，不必多一層。
- **你不想登入，但願意在那台電腦安裝 AI 工具**：[opencode](https://opencode.ai/) 的免費模型不用帳號，直接在那裡執行就能除錯。它是最接近 doorlet 的另一個選擇：

| | doorlet | 在那台電腦上直接用 opencode |
|---|---|---|
| 登入 | 那台電腦不用；大多數 AI 要在你那一邊登入 | 都不用 |
| 用哪個 AI | 你平常用的 | 它當時提供的免費模型，常更換 |
| 額度 | 依你的 AI 方案 | 免費，但有限：我們在一台電腦上順利用完整個過程；在另一台上，試了 6 個模型，第一次提問就都說額度用完 |
| 開始 | 一行指令，再輸入 6 位數 | [安裝](https://opencode.ai/docs/)後選模型。macOS 和 Linux 一行指令；Windows 要用 npm，或自己下載執行檔 |
| 清除 | [刪掉一個快取資料夾](#移除) | `opencode uninstall`，對話紀錄和設定要[自己刪](https://opencode.ai/docs/cli/) |
| 內容會經過 | 通道服務和你的 AI | 模型的提供者，不需要通道；有些[會用來改進模型](https://opencode.ai/docs/zen/) |

已經有慣用的 AI，就用 doorlet；完全沒有 AI 帳號，或不想經過通道，可以先試 opencode。

### 哪些電腦可以用

| | 需要 |
|---|---|
| Windows | Windows 10 或 Server 2016 以上，Intel、AMD、ARM 都可以；cmd、PowerShell 5.1 或 7、Git Bash 都行，PowerShell ISE 不行 |
| macOS | macOS 13 以上，Apple 或 Intel 晶片；內建的「終端機」就可以 |
| Linux | 核心 3.2 以上，x86 或 ARM，要有 `curl` 或 `wget`。沒有 `curl` 時：`wget -qO- https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh \| sh` |

終端機也從輸入那一行測到按 `Ctrl+C`：Windows 的 cmd、PowerShell 5.1 與 7、Git Bash，macOS 的 zsh，Linux 的 bash、zsh、fish、dash 與 tmux。斷線後都會回到原本的終端機。

由程式自動從下載測到斷線：Windows Server 2022 與 2025、ARM 版 Windows 11、macOS 15 與 26、Ubuntu 22.04 與 24.04。另外在容器裡測過 17 種 Linux 版本（從 CentOS 7、Alpine 到 Ubuntu 26.04），但沒有經過通道。目前真人只在 Windows 11 上用過。

不能用的情況：手機和平板、WSL 1、只能經由代理伺服器（proxy）上網的網路、[通道服務](#通道服務)全被擋住的網路，以及只准執行已簽章或已核准程式的電腦。

### 電腦沒有網路

doorlet 需要那台電腦能上網，可以用手機分享網路給它，再用同一支手機跟 AI 聊天。下載量大約 12 MB。這種接法我們還沒用 doorlet 實測過。

**它是故意不接網路的嗎？** 例如控制儀器或放機密資料的電腦，沒有許可就不要接。如果規定允許，你還是可以拍螢幕給 AI 看，再自己輸入指令；機密資料不要拍。

**電腦有 Wi-Fi 功能嗎？** 幾乎每台筆電都有。有的話直接連手機的 Wi-Fi 熱點就好，不用線，也不用手機的驅動程式。下面是給不能這樣連的電腦看的。

| 手機用 USB 接上電腦 | Windows | macOS | Linux |
|---|---|---|---|
| **安卓**：開啟「USB 網路共用」 | 通常接上就能用 | 只有部分機型可以，據說 Pixel 6 以後可以；Google 官方說不支援 Mac | 通常接上就能用 |
| **iPhone**：點「信任」，再開啟「個人熱點」→「允許其他人加入」 | 需要 Apple 的驅動程式，見下方 | 不用另外裝軟體 | 要有 `usbmuxd`，Ubuntu 通常已經有；沒有的話，中間加一支安卓手機（下面第 2 種方法） |

**沒有桌面的 Linux**（例如伺服器）可能不會自己向手機要網路位址。用 `ip -br link` 找出新出現的連線，例如 `usb0` 或 `enx…`，再執行 `sudo dhcpcd 名稱`（Ubuntu 22.04 和 Debian 12 用 `sudo dhclient 名稱`）。

**用 iPhone，但 Windows 沒有 Apple 的驅動程式？** Windows 本身沒有內建。請照順序試：

1. **藍牙。** 電腦要有藍牙，但不用裝 Apple 的軟體。在 iPhone 開啟「允許其他人加入」，再打開「藍牙」設定並停在那個畫面，然後和電腦配對。Windows 11 到「設定 → 藍牙與裝置 → 裝置」，展開你的 iPhone，按「個人區域網路 (PAN)」旁的「加入」，選「存取點」，再按「連線」。官方說明：[Apple](https://support.apple.com/zh-tw/111785)、[Microsoft](https://support.microsoft.com/zh-tw/windows/0d371763-6297-4eef-9d39-f8c469d181c2)。速度慢，大約 1～2 Mbps：下載要一兩分鐘，之後的指令都只是文字。
2. **中間加一支安卓手機**，沒有 SIM 卡的舊手機也行。讓它用 Wi-Fi 連上 iPhone 的熱點，再用 USB 接電腦並開啟「USB 網路共用」。有些手機不支援。
3. **網路線**：附近有路由器的話，直接接到電腦。
4. **用隨身碟帶驅動程式。** 步驟比較多，還要有系統管理員權限。我們還沒用 iPhone 實際試過，較新的機型不一定能用。用 iPhone 的「檔案」App 把三個檔案存到隨身碟：[Windows 版 iTunes](https://www.apple.com/itunes/download/win64)（200 MB，適用 64 位元的 Intel 或 AMD 電腦），以及 Microsoft 伺服器上的兩個 Apple 驅動程式：[USB 驅動程式](https://catalog.s.download.windowsupdate.com/d/msdownload/update/driver/drvs/2020/11/01d96dfd-2f6f-46f7-8bc3-fd82088996d2_a31ff7000e504855b3fa124bf27b3fe5bc4d0893.cab)，存成 `usb.cab`；[USB 網路驅動程式](https://catalog.s.download.windowsupdate.com/c/msdownload/update/driver/drvs/2017/11/netaapl_7503681835e08ce761c52858949731761e1fa5a1.cab)，存成 `net.cab`。只裝 iTunes 不夠，安裝檔裡沒有這兩個。在電腦上先安裝 iTunes，再用系統管理員身分打開 PowerShell，切換到隨身碟，執行：

   ```powershell
   mkdir C:\iphone-usb
   expand -F:* usb.cab C:\iphone-usb
   expand -F:* net.cab C:\iphone-usb
   pnputil /add-driver C:\iphone-usb\*.inf /install
   ```

   再重新接上 iPhone，點「信任」。

在 iPhone 上接乙太網路轉接器沒有用：就我們查到的資料，iPhone 不會從那裡分享網路。

### 選項

| | |
|---|---|
| `--read-only` | AI 只能讀取這個資料夾，不能執行指令 |
| `--minutes 30` | 配對後多久結束，預設 60 |
| `--via tunnl` | 只用這一個[通道服務](#通道服務)。不寫 `--via` 時，doorlet 會用第一個能用的 |
| `資料夾` | 放在最後，不寫就是目前的資料夾 |

要加選項時：

```sh
curl -fsSL https://github.com/Ifitpossible/doorlet/releases/latest/download/run.sh | sh -s -- --read-only ~/Documents/demo
```

```powershell
powershell -c "& ([scriptblock]::Create((irm https://github.com/Ifitpossible/doorlet/releases/latest/download/run.ps1))) --read-only C:\demo"
```

### 通道服務

通道服務會暫時給你的電腦一個公開網址，AI 才連得到。下面這些都不用帳號，只有 Cloudflare 要另外下載程式。**doorlet 會依序試前四個**，畫面會顯示現在用的是哪一個。通道中斷時，先花一分鐘重試同一個，再換別的。這時把畫面上的新網址告訴 AI 就好，不需要新的配對碼。

| `--via` | 服務 | 連接埠 | 要知道的事 |
|---|---|---|---|
| `pinggy` | [pinggy.io](https://pinggy.io/) | 443 | 60 分鐘後換網址 |
| `tunnl` | [tunnl.gg](https://tunnl.gg/) | 22 | 最長 24 小時；2 小時沒有流量也會斷 |
| `localhost.run` | [localhost.run](https://localhost.run/) | 22 | 不定時換網址；我們測到的間隔是 1 到 20 分鐘 |
| `serveo` | [serveo.net](https://serveo.net/) | 443 | **每 10 分鐘**換一次網址 |
| `srv.us` | [srv.us](https://srv.us/) | 22 | 指定時才會用：它沒有公布用來證明身分的金鑰 |
| `cloudflare` | [Cloudflare](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/trycloudflare/) | 7844 | 指定時才會用：你同意後才下載 `cloudflared`（約 50 MB）。目前（2026-12-30）新網址可能要等 10 分鐘才會通，斷線重連時也一樣（[Cloudflare 正在處理](https://github.com/cloudflare/cloudflared/issues/1835)），通了才會顯示配對碼 |

如果你的 AI 只能連到指定的網站，要允許正在使用的那一個：`*.free.pinggy.net`、`*.tunnl.gg`、`*.lhr.life` 或 `*.serveousercontent.com`。

**你的 AI 連不到網址？** 按 `Ctrl+C`，換一個服務重新開始，例如 `--via tunnl`。

沒有加入的：localtunnel，因為從你的電腦到它伺服器的那一段沒有加密；tunnelmole，因為它要用自己的通訊方式和少見的連接埠。

## 它會在你的電腦上做什麼

| | |
|---|---|
| 連線到 | `github.com`（只在下載時）、[通道服務](#通道服務)（依序嘗試，直到有一個能用），以及自己的新網址（每條通道最多連四次，確認能不能用）。用 `--via cloudflare` 時還有 `cloudflare-dns.com`，用來查新網址登記好了沒。doorlet 本身沒有遙測 |
| 寫入 | 快取資料夾裡的 `doorlet`（與 `cloudflared`）。除此之外，只有 AI 的指令會改動檔案 |
| 執行 | AI 要求的指令。Windows 用內建的 PowerShell 5.1，macOS 與 Linux 用 `bash`（沒有就用 `sh`） |
| 不會 | 開機自動啟動、自行要求管理員權限、自動更新 |

快取資料夾是 `~/.cache/doorlet`（有設定 `XDG_CACHE_HOME` 則依其位置），Windows 是 `%LOCALAPPDATA%\doorlet`。刪掉它就完全移除。

環境變數：`DOORLET_CACHE` 改變快取位置，`DOORLET_BASE` 改變啟動指令檔的下載來源（仍須符合校驗碼），`DOORLET_SESSION` 改變 AI 端 token 檔的位置。

### 移除

doorlet 不安裝任何東西，也不改設定：沒有 `PATH`、登錄檔、服務、開機啟動或防火牆規則，所以沒有東西要改回來。斷線之後，刪掉快取資料夾就好，可以手動刪，或執行一行指令（設定過 `DOORLET_CACHE` 或 `XDG_CACHE_HOME` 的話，要改成那個資料夾）：

```powershell
Remove-Item -Recurse "$env:LOCALAPPDATA\doorlet"
```

cmd：

```bat
rmdir /s "%LOCALAPPDATA%\doorlet"
```

```sh
rm -r ~/.cache/doorlet
```

**AI 改過的東西會留著。** 想復原的話，請在斷線前叫 AI 改回來；它執行過的指令都列在畫面上。

## 安全設計

**誰能連線**

- 程式只監聽 `127.0.0.1`，但通道會讓它**可從網際網路連到**，所以真正的防線是下面兩關。
- 第一關：隨機配對碼，約 137 位元，限用一次、5 分鐘失效。
- 第二關：AI 產生的 6 位數，由你輸入。電腦畫面不會顯示這個數字，在你輸入之前也不會顯示對方送來的任何文字，所以偷拍到配對碼的人無法藉由畫面騙你同意。輸錯 3 次就結束。
- 時間到或沒人能操作時，會自動斷線並結束。通道中斷時會自動重開，畫面顯示新網址和現在用的通道服務；已配對的 AI 拿到新網址就能繼續，不用重新配對。如果所有服務都連不上，大約 3 到 5 分鐘後結束（用 `--via cloudflare` 時可能更久）。電腦睡眠的時間也計入。

**配對後能做什麼**

- 預設模式：**你能做的，它都能做**，包括讀取你帳號裡的任何檔案、修改、刪除與連線到內部網路。沒有黑名單，因為那擋不住，只會讓人誤以為安全。
- 用系統管理員（root）開啟，AI 就有管理員權限；畫面會標示出來。沒有必要就不要這樣做。
- 指令沒有鍵盤輸入，所以不能代替你回答密碼提示。
- 斷線時會結束所有還在執行的指令。刻意脫離的程式（例如安裝成系統服務）除外；用 `sudo` 啟動的可能關不掉，這時會顯示警告。
- 在 Windows 視窗裡選取文字時，畫面會暫停，新的指令要等你按 `Esc` 才會執行，等超過約 20 秒就會拒絕。時間限制不受影響。
- `--read-only`：只能列出、讀取和搜尋一個資料夾裡的文字檔。拒絕符號連結、家目錄、系統資料夾，以及檔名像密碼或金鑰的檔案（清單在 `folder.go`；**盡力而為，不是保證**）。

**執行的程式**

- 啟動指令檔內含版本與校驗碼，只會執行那個版本。`cloudflared` 的版本、校驗碼與其他通道服務的主機金鑰都寫死在程式裡。
- 已安裝的 `cloudflared` 會直接使用，不另外檢查。
- 除了 Go 標準函式庫，只用 Go 團隊維護的 `golang.org/x/crypto` 與 `golang.org/x/sys`。

## 不能防範的事

- **通道服務看得到內容，也有能力冒用連線。** HTTPS 在使用中的通道服務那裡解密，所以它技術上拿得到 token，在預設模式下等於能執行指令。只想信任其中一家時，用 `--via` 指定。完全不能依賴這些服務的電腦，請不要使用。
- **AI 讀到的東西可能誘導它。** 記錄檔、網頁或程式碼裡藏的文字，可能讓 AI 執行你沒要求的指令。請看著畫面，不對勁就按 `Ctrl+C`。
- **AI 讀到的內容會進入對話紀錄**，由該 AI 服務保存。
- **發布者的 GitHub 帳號被入侵。** 指令檔、校驗碼與執行檔都來自同一處。
- **你的電腦已有惡意程式**，或有人能以你的帳號操作。
- **有人說服你讓他連進來**，例如自稱客服的來電者。你把配對碼給他，再輸入他告訴你的數字，他就進來了。
- 執行檔沒有 Windows 或 Apple 的開發者簽章，系統可能警告。
- 在 macOS 與 Linux 上強制終止 doorlet（`kill -9`）時，執行中的指令可能留下。Windows 會自動結束。
- 知道網址的人可以大量送出請求，讓連線變慢。
- pinggy.io 和 serveo.net 給的網址裡含有你的**對外 IP**，拿到網址的人看得到。
- 匿名通道沒有可用性保證，一段時間後會結束並換一個網址。如果服務把舊網址給了別人，而 AI 還在對它送請求，那個人會拿到 token，但還要知道新網址才能用。使用時受該服務的條款約束。

## AI 端

只有 `curl` 就能用，步驟寫在 `URL` 的首頁（原文在 `server.go` 的 `guide`）。也可以用同一個執行檔，token 會存在私人檔案，不會顯示：

```sh
echo 'XXXX-XXXX-…' | doorlet pair https://xxxx.free.pinggy.net   # 印出 6 位數，請使用者輸入
doorlet call run_command 'uname -a'
doorlet call run_command - < script.sh
doorlet call command_output 3   # 超過 15 秒（serveo 是 3 秒）的指令會給一個編號；不寫編號就列出全部
doorlet call stop_command 3
doorlet moved https://yyyy.free.pinggy.net   # 畫面顯示新網址時
doorlet forget                  # 刪除 token
```

`--read-only` 時的工具是 `list_files`、`read_file` 與 `search_text`。

`/mcp` 是 MCP Streamable HTTP 端點（只回 JSON，不用 SSE），可以使用同一個 Bearer token。沒有這個標頭時，先用配對碼呼叫工具 `pair`，再把拿到的 `session` 交給其他每個工具。配對之前，任何人都看得到工具名稱，但看不到電腦的任何資訊。

### 沒有 curl 時的請求

任何能送出 HTTPS 請求的程式都可以：

```
POST URL/pair               {"code":"配對碼","number":"程式產生的 6 位隨機數"}   → {"token":"…"}
GET  URL/tools              列出能做的事
POST URL/tool/run_command   內容就是要執行的指令
```

後兩種要加標頭 `Authorization: Bearer TOKEN`，而且要等使用者在電腦上輸入那 6 位數之後才有用。PowerShell 的 `Invoke-RestMethod` 會被當成瀏覽器而收到警告網頁，三種請求都要再加標頭：pinggy 是 `X-Pinggy-No-Screen: true`，tunnl.gg 是 `tunnl-skip-browser-warning: 1`，serveo 是 `serveo-skip-browser-warning: true`。

## 驗證與編譯

正式版由公開的 GitHub Actions 從 `main` 編譯，並附來源證明：

```sh
gh attestation verify doorlet-linux-amd64 --repo Ifitpossible/doorlet
```

用 `go.mod` 指定的 Go 版本自行編譯，應得到相同的校驗碼：

```sh
VERSION=v0.6.1 ./build.sh
```

測試：`go test ./...`。經過真實網路的測試：`go test -tags tunnel -run TestReal -v .`

安全問題請見 [SECURITY.md](SECURITY.md)（英文）。授權條款：[MIT](LICENSE)。
