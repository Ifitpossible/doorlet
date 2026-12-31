# Which AIs can use doorlet?

[繁體中文](AIs.zh-TW.md) · [Back to doorlet](../README.md)

The AI needs two things: it can **run commands of its own** (`curl` is enough), and those commands can **reach any address on the internet**. In theory, anything that can do both can use doorlet, also if it is not in this list. Searching the web or opening a page is not enough, but some of those AIs can use an [MCP connector](#cloud-with-an-mcp-connector) instead. Many chat AIs can run code, but we found few that let that code reach any address. One reason: planted instructions could otherwise make it [send your data away](https://developer.nvidia.com/blog/practical-security-guidance-for-sandboxing-agentic-workflows-and-managing-execution-risk).

The computer that needs help **never needs a sign-in**. "Sign-in" below is about the AI, on your own phone or computer. As of 2026-12-31; plans and prices change often.

| | No sign-in | Sign-in needed |
|---|---|---|
| **Cloud**: you chat in a browser or an app, and the AI has a computer of its own | None found | **Tested:** ChatGPT, Claude, Manus, Meta Muse, Gemini (its ordinary chat needs an [MCP connector](#cloud-with-an-mcp-connector)). **Not tested:** others below |
| **Local**: a tool on your own computer, with doorlet as the bridge to the other computer, the one that needs help | **Tested:** opencode. **Not tested:** local models | **Tested:** Antigravity CLI, Codex CLI. **Not tested:** Claude Code and others |

## Cloud, sign-in needed

Nothing to install; a phone is enough.

| AI | Cost | Tested | Notes |
|---|---|---|---|
| ChatGPT, ordinary chat | Free plan not tested | **Works** |  |
| Claude, ordinary chat | Free plan not tested | **Works** | First open up **Allow network egress** under Settings → Capabilities ([help](https://support.claude.com/en/articles/12111783-create-and-edit-files-with-claude)) |
| Gemini, task mode | Free plan not tested | **Partly** | If it cannot connect, turn on [Network access for remote computer](https://support.google.com/gemini/answer/18789153). Asks before each step, and may refuse some |
| Manus | [Free daily credits](https://help.manus.im/en/articles/11985189) | **Works** | Found and fixed a small fault by itself, with three commands in 22 seconds. Each task has [a computer of its own with networking](https://manus.im/blog/manus-sandbox) |
| Meta Muse | [Free for most uses](https://about.fb.com/news/2026/09/introducing-muse-personal-ai-agent/) | **Works** | Found and fixed a small fault by itself, with three commands in 8 seconds. A second agent approves what goes to the internet, and may refuse; in our test it did not. Being rolled out country by country |
| GitHub Codespaces, with a command-line AI in it | [120 free core-hours a month](https://docs.github.com/en/get-started/learning-about-github/githubs-plans) | Not tested | [Reaches the whole public internet](https://docs.github.com/en/codespaces/developing-in-a-codespace/connecting-to-a-private-network) |
| ChatGPT Work, on the web | Paid | Not tested | Its code [reaches the internet](https://simonwillison.net/2026/Aug/30/understanding-chatgpt-work/) (a user's report) |
| Codex cloud | Paid | Not tested | Turn on [Allow unrestricted internet access](https://learn.chatgpt.com/docs/environments/cloud-environments.md) in the environment |
| Claude Code on the web | [Subscription, from $20 a month](https://claude.com/pricing) | Not tested | The network is [limited by default](https://code.claude.com/docs/en/cloud-environments) |
| GitHub Copilot cloud agent | A Copilot plan | Not tested | Turn its [firewall](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-cloud-agent/customize-the-agent-firewall) off |
| Devin | [Paid, $20 a month](https://devin.ai/pricing) | Not tested | Open network unless a [profile limits it](https://docs.devin.ai/product-guides/security-profiles.md) |
| Cursor cloud agents | Paid | Not tested | [Internet by default](https://docs.grok.com/build/agents-window/cloud-agent/security-network.md) |
| Perplexity Computer | Paid | Not tested | Companies can [limit its network](https://www.perplexity.ai/help-center/en/articles/14092010-configuring-network-firewall-policy-for-computer) |

## Cloud, with an MCP connector

For chat AIs that cannot run commands of their own. Add the `MCP` address on the doorlet screen as a connector of your own; [here is how](../README.md#with-an-mcp-connector). All of them need a sign-in.

| AI | Cost | Tested | Notes |
|---|---|---|---|
| Gemini, ordinary chat | Free plan not tested | **Works** | Found and fixed a small fault by itself, with two commands in 15 seconds. You can add it only in the web app on a computer, not in the mobile app. It asks you to allow commands, maybe every time. The [official help](https://support.google.com/gemini/answer/17209137?hl=en) asks for: 18 or over, in the US, a personal account, in English, and History turned on |
| Claude, ordinary chat | [Every plan; the Free plan allows one](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) | **Works** | Found and fixed a small fault by itself, with two commands in 21 seconds. It shows a warning when you add the connector, and did not ask again before commands. It can use `curl` too, see above |
| Mistral | Free plan should do | Not tested | A [custom connector](https://docs.mistral.ai/vibe/work/web/connectors/mcp-connectors) can go without sign-in |
| ChatGPT | [The help names only Business, Enterprise and Edu](https://help.openai.com/en/articles/12584461-developer-mode-and-mcp-apps-in-chatgpt) | Not tested | On other plans, use `curl`, see above |

## Cloud, no sign-in

We found none. ChatGPT without signing in was tested: it has no tool to run commands.

## Local, no sign-in

| AI | Cost | Tested | Notes |
|---|---|---|---|
| **opencode** with its free models | [Free, "No account needed"](https://opencode.ai/) | **Works** | Tested on Linux through the tunnel, with Big Pickle and DeepSeek V4.1 Flash; two others were out of order that day. Free use is limited: on a Windows computer in another network, six models refused our first question with "Free usage limit reached". The models change often, and some, Big Pickle too, [may use what you send to improve the model](https://opencode.ai/docs/zen/) |
| A local model (Ollama, LM Studio) with opencode, [Cline](https://docs.cline.bot/joining-replit.md) or [Copilot CLI](https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/authenticate-copilot-cli) | Free | Not tested | Needs a strong computer. Small models may not manage the steps |

If you do not mind installing such a tool on the computer that needs help, you can also use it there directly, without doorlet. The two ways compared: [When you do not need doorlet](../README.md#when-you-do-not-need-doorlet).

## Local, sign-in needed

| AI | Cost | Tested | Notes |
|---|---|---|---|
| Antigravity CLI (`agy`) | [Free with a quota](https://antigravity.google/pricing) | **Works** without a tunnel | Tested on Windows, with doorlet on the same computer |
| Codex CLI | Free plan not tested | **Works** without a tunnel | Tested the same way: 0.180 on Windows, with its sandbox off (`danger-full-access`). With a sandbox, first [allow network access](https://developers.openai.com/codex/agent-approvals-security.md). With the sandbox of version 0.177, no command would run |
| Claude Code | [Subscription, from $20 a month](https://claude.com/pricing), or an API key | Not tested |  |
| ChatGPT Work, in the desktop app | [On every plan, also Free](https://openai.com/index/chatgpt-for-your-most-ambitious-work/) | Not tested | We found no clear word on its network in the free plan |

## Does not work, or probably not

- **Microsoft Copilot chat**: it runs code, but [a user's report about a Microsoft agent](https://techcommunity.microsoft.com/discussions/microsoft-copilot/urls-not-accessible-when-running-python-script-in-sandbox/4542482) says that the sandbox blocks addresses.
- **Grok, ordinary chat**: it runs code; for the same tool in its API, the maker says [no access to external networks](https://docs.x.ai/docs/guides/tools/code-execution-tool).
- **duck.ai**: nothing says that it can run commands.
- **Google Jules**: [closes on 2026-12-31](https://jules.google/docs/changelog/).
- **Google Colab**: please do not. Its [rules](https://research.google.com/colaboratory/faq.html) forbid remote control on the free plan.

## Not known

Kimi, Qwen Chat, DeepSeek, Z.ai, MiniMax Agent, Genspark, Mistral, Grok Bot, Copilot Tasks, Replit Agent, Poe, HuggingChat, Doubao/Coze: we found no clear word on what their sandbox can reach. You can ask such an AI: "Can you run `curl` yourself, and can it reach any website?" Only a real try shows it.

**Did you try one?** [Please tell how it went](https://github.com/Ifitpossible/doorlet/issues/new?template=feedback.yml), also if it failed.
