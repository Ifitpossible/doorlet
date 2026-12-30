# 哪些 AI 可以用 doorlet？

[English](AIs.md) · [回到 doorlet](../README.zh-TW.md)

AI 要有兩樣東西：能**自己執行指令**（有 `curl` 就夠），而且那些指令能**連到網路上的任何網址**。只能搜尋或開網頁的不夠。很多聊天 AI 能執行程式，但我們找到的裡面，很少能讓程式連到任何網址。原因之一是避免網頁或檔案裡的陷阱[把你的資料傳出去](https://developer.nvidia.com/blog/practical-security-guidance-for-sandboxing-agentic-workflows-and-managing-execution-risk)。

需要除錯的電腦永遠不必登入帳號；下面寫的是 *AI 那一端* 需要什麼。資料日期 2026-12-30，方案和價格常會變。

## 實測過

| AI | 帳號 | 結果 |
|---|---|---|
| ChatGPT 一般聊天 | 要；免費版沒測過 | 可以 |
| ChatGPT 未登入 | 不用 | 不行：沒有執行指令的工具 |
| Claude 一般聊天 | 要；免費版沒測過 | 可以，但要先在 Settings → Capabilities 開放 **Allow network egress**（[說明](https://support.claude.com/en/articles/12111783-create-and-edit-files-with-claude)） |
| Gemini 任務模式 | 要；免費版沒測過 | 部分可以：每一步都要你允許，也可能自己拒絕。要開 [Network access for remote computer](https://support.google.com/gemini/answer/18789153) |
| Gemini 一般聊天 | 要 | 不行：沒有執行指令的工具 |
| **opencode**，Linux，用免費模型 Big Pickle 或 DeepSeek V4.1 Flash | **不用** | 可以：經過通道完成配對並讀檔。當天另外兩個免費模型故障 |
| Antigravity CLI（`agy`），Windows | Google 帳號，[免費但有額度](https://antigravity.google/pricing) | 可以：在同一台電腦上、不經通道，完成配對並讀檔 |
| Codex CLI 0.180，Windows | 要 | 關掉它的沙盒（`danger-full-access`）時可以：在同一台電腦上、不經通道，完成配對並讀檔。0.177 的 `workspace-write` 沙盒開不了終端機。使用沙盒時，要先[允許連網](https://developers.openai.com/codex/agent-approvals-security.md) |

## 不用帳號

- **[opencode](https://opencode.ai/)** 官方寫明免費模型「No account needed」。免費模型常更換，有些（包括 Big Pickle）[可能會用你的內容改進模型](https://opencode.ai/docs/zen/)，不要讓它看到私人資料。
- **本機模型**（Ollama、LM Studio）配上 opencode、Cline 或 Goose 這類工具。沒測過；小模型不一定做得完這些步驟。

請在你自己的電腦上執行它們。如果你不介意在需要除錯的電腦上安裝這種工具，也可以直接在那裡用，不需要 doorlet。

## 免費帳號應該可以（還沒有人測過）

| AI | 理由 |
|---|---|
| Manus | 每個任務都有[自己的電腦，可以連網](https://manus.im/blog/manus-sandbox)；[每天有免費點數](https://help.manus.im/en/articles/11985189) |
| Meta Muse | [有自己的雲端電腦](https://about.fb.com/news/2026/09/introducing-muse-personal-ai-agent/)，大部分用途免費，逐國開放。連網要經過另一個代理程式核准，可能被拒絕 |
| ChatGPT Work，桌面版 | [所有方案都有，包括免費版](https://openai.com/index/chatgpt-for-your-most-ambitious-work/)。免費版能不能連網，找不到明確說明 |
| GitHub Codespaces，在裡面執行命令列 AI | [可以連到整個公開網路](https://docs.github.com/en/codespaces/developing-in-a-codespace/connecting-to-a-private-network)；[每月免費 120 核心小時](https://docs.github.com/en/get-started/learning-about-github/githubs-plans) |

## 應該可以，但要付費（還沒有人測過）

| AI | 需要 |
|---|---|
| ChatGPT Work，網頁版 | 付費方案。它的程式[可以連網](https://simonwillison.net/2026/Aug/30/understanding-chatgpt-work/)（使用者的說法） |
| Codex 雲端版 | ChatGPT 付費方案，並在環境裡開啟 [Allow unrestricted internet access](https://learn.chatgpt.com/docs/environments/cloud-environments.md) |
| Claude Code，網頁版或裝在你的電腦上 | [Pro，每月 20 美元](https://claude.com/pricing)。網頁版的網路[預設有限制](https://code.claude.com/docs/en/cloud-environments) |
| GitHub Copilot 雲端代理 | Copilot 方案，並關閉它的[防火牆](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-cloud-agent/customize-the-agent-firewall) |
| Devin | [Pro，每月 20 美元](https://devin.ai/pricing)。除非有[設定檔限制](https://docs.devin.ai/product-guides/security-profiles.md)，否則可以連網 |
| Cursor 雲端代理 | 付費方案。[預設可以連網](https://docs.grok.com/build/agents-window/cloud-agent/security-network.md) |
| Perplexity Computer | 付費方案。公司可以[限制它的網路](https://www.perplexity.ai/help-center/en/articles/14092010-configuring-network-firewall-policy-for-computer) |

## 大概不行

- **Microsoft Copilot 聊天**：能執行程式，但[有使用者回報 Microsoft 的一個代理程式](https://techcommunity.microsoft.com/discussions/microsoft-copilot/urls-not-accessible-when-running-python-script-in-sandbox/4542482)，它的沙盒會擋網址。
- **Grok 一般聊天**：能執行程式；官方說明 API 裡的同一個工具[不能連到外部網路](https://docs.x.ai/docs/guides/tools/code-execution-tool)。
- **Google Jules**：[2026-12-31 停止服務](https://jules.google/docs/changelog/)。
- **duck.ai**：沒有任何說明提到它能執行指令。
- **Google Colab**：請不要用。它的[規定](https://research.google.com/colaboratory/faq.html)禁止免費版做遠端控制。

## 還不知道

Kimi、Qwen Chat、DeepSeek、Z.ai、MiniMax Agent、Genspark、Mistral、Grok Bot、Copilot Tasks、Replit Agent、Poe、HuggingChat、豆包／扣子：找不到它們的沙盒能連到哪裡的明確說明。

**你試過其中一個嗎？** [請說一聲結果](https://github.com/Ifitpossible/doorlet/issues/new?template=feedback.zh-TW.yml)，失敗也很有用。
