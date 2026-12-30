# Which AIs can use doorlet?

[繁體中文](AIs.zh-TW.md) · [Back to doorlet](../README.md)

The AI needs two things: it can **run commands of its own** (`curl` is enough), and those commands can **reach any address on the internet**. Searching the web or opening a page is not enough. Many chat AIs can run code, but few let that code reach the internet, mostly so that a trick on a web page or in a file cannot send your data away.

The computer that needs help never needs an account. The table says what the *AI's* side needs. As of 2026-12-30; plans and prices change often.

## Tested

| AI | Account | Result |
|---|---|---|
| ChatGPT, ordinary chat | Yes. Free plan not tested | Works |
| ChatGPT, not signed in | No | Does not work: no tool to run commands |
| Claude, ordinary chat | Yes. Free plan not tested | Works after **Allow network egress** is opened up under Settings → Capabilities ([help](https://support.claude.com/en/articles/12111783-create-and-edit-files-with-claude)) |
| Gemini, task mode | Yes. Free plan not tested | Partly: it asks before each step and may refuse some. Needs [Network access for remote computer](https://support.google.com/gemini/answer/18789153) |
| Gemini, ordinary chat | Yes | Does not work: no tool to run commands |
| **opencode** on Linux, with its free models Big Pickle or DeepSeek V4.1 Flash | **None** | Works: paired and read a file through the tunnel. Two other free models were out of order that day |
| Antigravity CLI (`agy`) on Windows | Google account; [free with a quota](https://antigravity.google/pricing) | Works: paired and read a file, on the same computer without a tunnel |
| Codex CLI 0.180 on Windows | Yes | Works with its sandbox off (`danger-full-access`): paired and read a file, on the same computer without a tunnel. In the `workspace-write` sandbox, 0.177 could not start a shell. With a sandbox, [allow network access](https://developers.openai.com/codex/agent-approvals-security.md) first |

## No account needed

- **[opencode](https://opencode.ai/)** says "No account needed" for its free models. They change often, and some may use what you send to improve the model: do not show them anything private.
- **A local model** (Ollama, LM Studio) with an agent such as opencode, Cline or Goose. Not tested. Small models may not manage the steps.

Run them on a computer of your own. If you do not mind installing such a tool on the computer that needs help, you can also use it there directly, without doorlet.

## Should work with a free account (nobody has tested it)

| AI | Why we think so |
|---|---|
| Manus | Each task has [a computer of its own with networking](https://manus.im/blog/manus-sandbox); free daily credits |
| Meta Muse | [A cloud computer of its own](https://about.fb.com/news/2026/09/introducing-muse-personal-ai-agent/), free for most uses. A second agent must approve what goes to the internet, and may refuse |
| Google Jules | [A virtual machine with internet access](https://jules.google/docs/faq/). Made for GitHub projects; [daily limit](https://jules.google/docs/usage-limits/) |
| GitHub Codespaces, with a command-line AI in it | [Reaches the whole public internet](https://docs.github.com/en/codespaces/developing-in-a-codespace/connecting-to-a-private-network); free hours every month |

## Should work, but costs money (nobody has tested it)

| AI | Needs |
|---|---|
| ChatGPT Work | [A paid plan, from $20 a month](https://simonwillison.net/2026/Aug/30/understanding-chatgpt-work/) (not an official source) |
| Codex cloud | A paid ChatGPT plan, and [Allow unrestricted internet access](https://learn.chatgpt.com/docs/environments/cloud-environments.md) in the environment |
| Claude Code, on the web or on your computer | [Pro, $20 a month](https://claude.com/pricing). On the web the network is [limited by default](https://code.claude.com/docs/en/cloud-environments) |
| GitHub Copilot cloud agent | A Copilot plan, and the [firewall](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-cloud-agent/customize-the-agent-firewall) turned off |
| Devin | [Pro, $20 a month](https://devin.ai/pricing) |
| Perplexity Computer | A paid plan. Companies can [limit its network](https://www.perplexity.ai/help-center/en/articles/14092010-configuring-network-firewall-policy-for-computer) |

## Probably not

- **Microsoft Copilot chat, Grok ordinary chat, Mistral's code interpreter**: they run code, but by the reports that we found without internet access.
- **duck.ai**: nothing says that it can run commands.
- **Google Colab**: please do not. Its [rules](https://research.google.com/colaboratory/faq.html) forbid remote control on the free plan.

## Not known

Kimi, Qwen Chat, DeepSeek, Z.ai, MiniMax Agent, Genspark, Grok Bot, Copilot Tasks, Cursor cloud agents, Replit Agent, Poe, HuggingChat, Doubao/Coze: we found no clear word on what their sandbox can reach.

**Did you try one?** [Please tell how it went](https://github.com/Ifitpossible/doorlet/issues/new?template=feedback.yml), also if it failed.
