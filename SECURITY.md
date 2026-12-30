# Security policy

## Reporting a problem

Please report it privately through **Security → Report a vulnerability** in this repository, not in a public issue. Include the version (`doorlet --version`), the operating system and the steps to reproduce it. One person maintains this project, so an answer may take time.

Only the latest version gets security fixes.

## Threat model

| Who | What must hold |
|---|---|
| A stranger who knows the tunnel's address | Cannot run commands or read any file. Learns nothing about the computer except the public IP address, which is part of a pinggy.io or serveo.net address. May slow the connection down |
| Somebody who saw a photo of the code | Can use the code first, but can do nothing unless you type their 6-digit number. Until then the computer shows no text that they send |
| A malicious web page in the user's browser | Every request with an `Origin` is refused |
| Somebody who gets an old address after the tunnel was replaced | May receive the token if the AI still sends requests there, but cannot use it without the new address |
| A paired AI, by default | Can do whatever the person who started doorlet can do. Every command is shown in full before it runs, and control characters cannot hide it. Commands end with the session, or a warning appears if that fails |
| A paired but misled AI, with `--read-only` | Can only read the files of the shared folder that are not filtered out. Cannot write, run anything or leave the folder |
| Other users of the same computer | Cannot read the token or swap the program (macOS and Linux; on Windows this depends on the rights of the user's profile folder) |
| A false tunnel service | Without the host key fixed in the program there is no connection. The four services that are tried by themselves publish that key; srv.us does not. For Cloudflare, `cloudflared` checks this itself |
| Somebody who reads the chat of an AI that uses the MCP connector | The session is in that chat, because a connector has no file to keep it in. With the address it works until the session ends, so do not share the chat before that. With `curl` the token stays in a file |
| A tunnel service that the person does not want | With `--via NAME` no other service is used. Without it, the screen names the one in use, also after a change |
| A malicious server, towards the AI's side | Redirects are not followed, replies are limited in size, and control characters are filtered |

**Out of scope:** a tunnel service or GitHub that is malicious or broken into; a user account or computer that is already compromised; a person who is talked into giving a stranger the code and typing their number; how an AI service keeps what it reads; harm done by a paired AI in the default mode; programs that detach on purpose and go on after the connection ends; and, on macOS and Linux, commands that stay after doorlet was killed by force (`kill -9`) or that were started with `sudo`.

Any way to break a row of this table is a security problem.
