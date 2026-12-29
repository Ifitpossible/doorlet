# pocketlink

只要有終端機，就能把電腦上的**一個資料夾**以**唯讀**方式，暫時分享給已配對的 AI。不需要安裝 Python 等執行環境（但需要 `curl` 或 `wget`），不需要系統管理員權限或 Cloudflare 帳號，電腦也不需要登入 AI 服務。

*Share one local folder, read-only and temporarily, with a paired AI over MCP. Needs only a terminal.*

> **雛形。** 只經過 AI 審查，沒有經過專業的獨立安全稽核。請先用不重要的資料夾測試。公司或學校的電腦請先取得許可；如果被資安系統擋下，請不要繞過。

## 使用

> 以下以 `v0.3.0` 為例。請到 [Releases](https://github.com/Ifitpossible/pocketlink/releases) 確認有這個版本。

**macOS / Linux**

```sh
sh -c "$(curl -fsSL https://github.com/Ifitpossible/pocketlink/releases/download/v0.3.0/run.sh)" pocketlink ~/Documents/demo
```

沒有 `curl` 時，把 `curl -fsSL` 換成 `wget -qO-`。部分極簡系統（busybox）的 `wget` 不檢查網站憑證，請避免使用。

**Windows（PowerShell）**

```powershell
& ([scriptblock]::Create((irm https://github.com/Ifitpossible/pocketlink/releases/download/v0.3.0/run.ps1))) C:\demo
```

**不想直接執行網路上的指令檔？** 這很合理。從 Releases 下載對應的執行檔與 `SHA256SUMS`，自行比對後直接執行，或用下方方法驗證來源、自行編譯。

接著：

1. 沒有 `cloudflared` 時，會先列出版本、來源、校驗碼與條款，**你同意後**才下載。
2. 畫面出現 `URL` 與 `CODE`。拍照或輸入給你的 AI。**照片等於配對碼，不要給其他人看到。**
3. AI 會在**你和它的對話裡**告訴你一組 **6 位數**，在電腦上輸入它，AI 才讀得到檔案。只輸入從對話裡看到的數字。
   - 電腦要你輸入數字，但 AI 說配對被拒絕，代表**有別人先用了配對碼**。按 `Ctrl+C` 重來。
4. 按 `Ctrl+C` 隨時斷線。配對後預設 60 分鐘結束，可在資料夾前加 `--minutes 30` 調整。

## 它會在你的電腦上做什麼

| | |
|---|---|
| 連線到 | `github.com` 與 `api.github.com`（含 GitHub 的下載主機），只在需要下載時。`cloudflared` 會連到 Cloudflare 的 `api.trycloudflare.com` 與通道伺服器（對外 7844 連接埠）。pocketlink 本身沒有遙測 |
| 寫入 | 快取資料夾裡的 `pocketlink`、`cloudflared` 與其校驗碼；執行期間另有一個空白的暫存設定檔。**不會寫入你分享的資料夾** |
| 執行 | 只有 `cloudflared tunnel`，用來開匿名通道，結束時一併關閉；萬一關不掉會顯示警告 |
| 不會 | 開機自動啟動、要求管理員權限、自動更新 |

快取資料夾是 `~/.cache/pocketlink`（有設定 `XDG_CACHE_HOME` 則依其位置），Windows 是 `%LOCALAPPDATA%\pocketlink`。刪掉它就完全移除。已安裝的 `cloudflared` 會直接使用，不另外檢查。

環境變數：`POCKETLINK_CACHE` 改變快取位置，`POCKETLINK_BASE` 改變啟動指令檔的下載來源（仍須符合校驗碼），`POCKETLINK_SESSION` 改變 AI 端 token 檔的位置。

## 安全設計

**誰能連線**

- 程式只監聽 `127.0.0.1`，但通道會讓配對頁面**可從網際網路連到**，所以真正的防線是下面兩關。
- 第一關：隨機配對碼，約 137 位元，限用一次、5 分鐘失效。
- 第二關：AI 自己產生的 6 位數，由你輸入。電腦畫面不會顯示這個數字，也不會顯示對方送來的任何文字，所以偷拍到配對碼的人無法藉由畫面騙你同意。輸錯 3 次就結束。
- 配對碼過期、6 位數輸錯 3 次、時間到或沒人能操作時，會自動斷線並結束。電腦睡眠的時間也計入。

**能讀到什麼**

- 只能列出、讀取和搜尋文字檔。沒有寫入，也沒有執行指令。
- 所有存取都限制在分享的資料夾內（Go `os.Root`），並拒絕符號連結。
- 拒絕分享家目錄與其上層、磁碟根目錄、常見的系統與應用程式資料夾、隱藏資料夾；macOS 與 Linux 上也拒絕掛載點。
- 不提供隱藏檔，以及檔名像密碼或金鑰的檔案（清單在 `folder.go`）。**這只是盡力而為，不是保證。**
- 每次讀檔、列表與搜尋，以及搜尋結果來自哪些檔案，都會顯示在畫面上。

**執行的程式**

- 啟動指令檔內含固定版本與校驗碼，只會執行那個版本。要更新就換新版指令。
- 快取資料夾若能被其他使用者修改，就拒絕執行（macOS 與 Linux）。下載的 `cloudflared` 每次執行前重新比對，超過 30 天重新下載。
- 只用 Go 標準函式庫，沒有第三方套件。

## 不能防範的事

- **機密放在檔名普通的檔案裡**，例如 `筆記.txt`，照樣讀得到。資料夾裡的硬連結也分辨不出來。
- **AI 讀到的內容會進入對話紀錄**，由該 AI 服務保存。
- **檔案內容可能藏有誘導 AI 的文字。** 本工具不能阻止 AI 相信它。
- **Cloudflare 看得到傳輸內容**，因為 HTTPS 在那裡解密。
- **發布者的 GitHub 帳號被入侵。** 指令檔、校驗碼與執行檔都來自同一處；`cloudflared` 的校驗碼也來自 GitHub。
- **你的電腦已有惡意程式**，或有人能以你的帳號操作。
- 執行檔沒有 Windows 或 Apple 的開發者簽章，系統可能警告。
- 在 macOS 上強制終止（`kill -9`）時，`cloudflared` 可能留下，請用 `pkill cloudflared` 或活動監視器結束它。Linux 與 Windows 會自動結束。
- 知道網址的人可以大量送出請求，讓連線變慢，但讀不到檔案。
- 匿名通道供測試用，沒有可用性保證，並受 [Cloudflare 條款](https://www.cloudflare.com/website-terms/)約束。

## AI 端

同一個執行檔。配對碼從標準輸入讀取，token 存在私人檔案，不會顯示。

```sh
echo 'XXXX-XXXX-…' | pocketlink pair https://xxxx.trycloudflare.com   # 印出 6 位數，請使用者輸入
pocketlink call list_files
pocketlink call read_file '{"path": "note.txt"}'
pocketlink call search_text '{"text": "hello"}'
pocketlink forget   # 刪除 token
```

`/mcp` 是 MCP Streamable HTTP 端點（只回 JSON，不用 SSE），需要 Bearer token。目前沒有 OAuth，所以不能直接加為 claude.ai 自訂連接器。

## 驗證與編譯

正式版由公開的 GitHub Actions 從標籤編譯，並附來源證明：

```sh
gh attestation verify pocketlink-linux-amd64 --repo Ifitpossible/pocketlink
```

用 `go.mod` 指定的 Go 版本自行編譯，應得到相同的校驗碼：

```sh
VERSION=v0.3.0 ./build.sh
```

測試：`go test ./...`。經過真實 Cloudflare 網路的測試：`go test -tags tunnel -run TestRealTunnel -v .`

安全問題請見 [SECURITY.md](SECURITY.md)。授權條款：[MIT](LICENSE)。
