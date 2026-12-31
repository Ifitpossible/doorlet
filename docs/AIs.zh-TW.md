# 哪些 AI 可以用 doorlet？

[English](AIs.md) · [回到 doorlet](../README.zh-TW.md)

AI 要有兩樣東西：能**自己執行指令**（有 `curl` 就夠），而且那些指令能**連到網路上的任何網址**。理論上，做得到這兩點的都能用，不在這份清單上也一樣。只能搜尋或開網頁的不夠，但有些可以改用 [MCP 連接器](#雲端用-mcp-連接器)。很多聊天 AI 能執行程式，但我們找到的裡面，很少能讓程式連到任何網址。原因之一是避免藏在內容裡的指令[把你的資料傳出去](https://developer.nvidia.com/blog/practical-security-guidance-for-sandboxing-agentic-workflows-and-managing-execution-risk)。

需要除錯的電腦**永遠不必登入**；下面說的「登入」是指 AI，在你自己的手機或電腦上。資料日期 2026-12-31，方案和價格常會變。

| | 不用登入 | 需要登入 |
|---|---|---|
| **雲端**：在瀏覽器或 App 裡聊天，AI 有自己的電腦 | 沒有找到 | **實測過**：ChatGPT、Claude、Manus、Meta Muse、Gemini（一般聊天要用 [MCP 連接器](#雲端用-mcp-連接器)）。**還沒測**：下面的其他幾種 |
| **本地**：裝在你自己電腦上的工具，用 doorlet 當橋，操作另一台需要除錯的電腦 | **實測過**：opencode。**還沒測**：本地模型 | **實測過**：Antigravity CLI、Codex CLI。**還沒測**：Claude Code 等 |

## 雲端，需要登入

不用安裝，用手機就行。

| AI | 費用 | 實測 | 備註 |
|---|---|---|---|
| ChatGPT 一般聊天 | 免費版還沒測 | **可以** |  |
| Claude 一般聊天 | 免費版還沒測 | **可以** | 先在 Settings → Capabilities 開放 **Allow network egress**（[說明](https://support.claude.com/en/articles/12111783-create-and-edit-files-with-claude)） |
| Gemini 任務模式 | 免費版還沒測 | **部分可以** | 連不到時，請開啟 [Network access for remote computer](https://support.google.com/gemini/answer/18789153)。每一步都要你允許，也可能自己拒絕 |
| Manus | [每天有免費點數](https://help.manus.im/en/articles/11985189) | **可以** | 自己找出並修好一個小錯誤，用了 3 個指令、22 秒。每個任務都有[自己的電腦，可以連網](https://manus.im/blog/manus-sandbox) |
| Meta Muse | [大部分用途免費](https://about.fb.com/news/2026/09/introducing-muse-personal-ai-agent/) | **可以** | 自己找出並修好一個小錯誤，用了 3 個指令、8 秒。連網要經過另一個代理程式核准，可能被拒絕；我們測的時候沒有。陸續在各國開放 |
| GitHub Codespaces，在裡面執行命令列 AI | [每月免費 120 核心小時](https://docs.github.com/en/get-started/learning-about-github/githubs-plans) | 還沒測 | [可以連到整個公開網路](https://docs.github.com/en/codespaces/developing-in-a-codespace/connecting-to-a-private-network) |
| ChatGPT Work，網頁版 | 付費 | 還沒測 | 它的程式[可以連網](https://simonwillison.net/2026/Aug/30/understanding-chatgpt-work/)（使用者的說法） |
| Codex 雲端版 | 付費 | 還沒測 | 在環境裡開啟 [Allow unrestricted internet access](https://learn.chatgpt.com/docs/environments/cloud-environments.md) |
| Claude Code 網頁版 | [要訂閱，每月 20 美元起](https://claude.com/pricing) | 還沒測 | 網路[預設有限制](https://code.claude.com/docs/en/cloud-environments) |
| GitHub Copilot 雲端代理 | Copilot 方案 | 還沒測 | 要關閉它的[防火牆](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-cloud-agent/customize-the-agent-firewall) |
| Devin | [付費，每月 20 美元](https://devin.ai/pricing) | 還沒測 | 除非有[設定檔限制](https://docs.devin.ai/product-guides/security-profiles.md)，否則可以連網 |
| Cursor 雲端代理 | 付費 | 還沒測 | [預設可以連網](https://docs.grok.com/build/agents-window/cloud-agent/security-network.md) |
| Perplexity Computer | 付費 | 還沒測 | 公司可以[限制它的網路](https://www.perplexity.ai/help-center/en/articles/14092010-configuring-network-firewall-policy-for-computer) |

## 雲端，用 MCP 連接器

給不能自己執行指令的聊天 AI。把 doorlet 畫面上的 `MCP` 網址加成自訂連接器，[做法在這裡](../README.zh-TW.md#用-mcp-連接器)。都要登入。

| AI | 費用 | 實測 | 備註 |
|---|---|---|---|
| Gemini 一般聊天 | 免費版還沒測 | **可以** | 自己找出並修好一個小錯誤，用了 2 個指令、15 秒。只能在電腦的網頁版新增，手機 App 不行。執行指令前會要你允許，可能每次都問。[官方說明](https://support.google.com/gemini/answer/17209137?hl=en)寫只開放給美國、滿 18 歲的個人帳號和英文介面，而且要開啟 History |
| Claude 一般聊天 | [所有方案都有，免費版只能加一個](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) | **可以** | 自己找出並修好一個小錯誤，用了 2 個指令、21 秒。新增時會顯示風險提示；執行指令前沒有再問。它也能用 `curl`，見上表 |
| Mistral | 免費版應該可以 | 還沒測 | [自訂連接器](https://docs.mistral.ai/vibe/work/web/connectors/mcp-connectors)可以選不用登入 |
| ChatGPT | [說明只列出 Business、Enterprise、Edu](https://help.openai.com/en/articles/12584461-developer-mode-and-mcp-apps-in-chatgpt) | 還沒測 | 其他方案請用 `curl`，見上表 |

## 雲端，不用登入

沒有找到。未登入的 ChatGPT 實測過：它沒有執行指令的工具。

## 本地，不用登入

| AI | 費用 | 實測 | 備註 |
|---|---|---|---|
| **opencode**，用它的免費模型 | [免費，官方寫明「No account needed」](https://opencode.ai/) | **可以** | 在 Linux 上經過通道測過 Big Pickle 和 DeepSeek V4.1 Flash；另外兩個當天故障。免費使用有額度：在另一個網路的 Windows 電腦上，6 個模型第一次提問就回「Free usage limit reached」。免費模型常更換，有些（包括 Big Pickle）[可能會用你的內容改進模型](https://opencode.ai/docs/zen/) |
| 本地模型（Ollama、LM Studio）配上 opencode、[Cline](https://docs.cline.bot/joining-replit.md) 或 [Copilot CLI](https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/authenticate-copilot-cli) | 免費 | 還沒測 | 電腦要夠力。小模型不一定做得完這些步驟 |

如果你不介意在需要除錯的電腦上安裝這種工具，也可以直接在那裡用，不需要 doorlet。兩種做法的比較：[什麼時候不需要 doorlet](../README.zh-TW.md#什麼時候不需要-doorlet)。

## 本地，需要登入

| AI | 費用 | 實測 | 備註 |
|---|---|---|---|
| Antigravity CLI（`agy`） | [免費但有額度](https://antigravity.google/pricing) | **可以**（沒有經過通道） | 在 Windows 上測過，doorlet 在同一台電腦上 |
| Codex CLI | 免費版還沒測 | **可以**（沒有經過通道） | 同樣的測法：Windows 上的 0.180，關掉沙盒（`danger-full-access`）。使用沙盒時要先[允許連網](https://developers.openai.com/codex/agent-approvals-security.md)。0.177 版的沙盒裡，任何指令都無法執行 |
| Claude Code | [要訂閱，每月 20 美元起](https://claude.com/pricing)，或用 API 金鑰 | 還沒測 |  |
| ChatGPT Work，桌面版 | [所有方案都有，包括免費版](https://openai.com/index/chatgpt-for-your-most-ambitious-work/) | 還沒測 | 免費版能不能連網，找不到明確說明 |

## 不行，或大概不行

- **Microsoft Copilot 聊天**：能執行程式，但[有使用者回報 Microsoft 的一個代理程式](https://techcommunity.microsoft.com/discussions/microsoft-copilot/urls-not-accessible-when-running-python-script-in-sandbox/4542482)，它的沙盒會擋網址。
- **Grok 一般聊天**：能執行程式；官方說明 API 裡的同一個工具[不能連到外部網路](https://docs.x.ai/docs/guides/tools/code-execution-tool)。
- **duck.ai**：沒有任何說明提到它能執行指令。
- **Google Jules**：[2026-12-31 停止服務](https://jules.google/docs/changelog/)。
- **Google Colab**：請不要用。它的[規定](https://research.google.com/colaboratory/faq.html)禁止免費版做遠端控制。

## 還不知道

Kimi、Qwen Chat、DeepSeek、Z.ai、MiniMax Agent、Genspark、Mistral、Grok Bot、Copilot Tasks、Replit Agent、Poe、HuggingChat、豆包／扣子：找不到它們的沙盒能連到哪裡的明確說明。你可以直接問那個 AI：「你能自己執行 `curl` 嗎？能連到任何網站嗎？」但實際試過才算數。

**你試過其中一個嗎？** [請說一聲結果](https://github.com/Ifitpossible/doorlet/issues/new?template=feedback.zh-TW.yml)，失敗也很有用。
