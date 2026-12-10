# Send Email

```toml
[[send_email]]
name = "EMAIL"
# destination_address = "ops@example.com"                       # only this recipient
# allowed_destination_addresses = ["a@example.com", "b@example.com"]
# allowed_sender_addresses = ["hello@example.com"]
```

Two ways to send, both through `env.EMAIL.send(...)`:

```js
import { EmailMessage } from "cloudflare:email";

await env.EMAIL.send({ from: "hello@example.com", to: ["you@example.org"], cc, bcc, replyTo,
  subject: "Hi", text: "plain", html: "<b>rich</b>", headers: { "X-Tag": "demo" } });   // addresses may be { email, name }

await env.EMAIL.send(new EmailMessage("hello@example.com", "you@example.org", rawMimeString));
```

The builder makes a UTF-8 message (multipart/alternative when both `text` and `html` are given) with a Message-ID and Date; `Bcc` recipients are in the envelope only. The raw form sends your MIME as it is, with the two addresses as the envelope. `send()` returns `{messageId}`. Attachments are not supported in the builder (send raw MIME for those).

Checks, in order: the binding's lists (a recipient or sender outside them is refused), the operator's sender policy (see below), a daily cap per tenant (100 recipients), at most 50 recipients and 25 MiB per message, and header safety (CR/LF in addresses, names, subjects or header values, and the headers From, To, Cc, Bcc, Subject, Date, Message-ID, Content-Type and similar, are refused).

Backing: an SMTP server chosen by the operator. Workers never see its address or credentials.

| Variable | Meaning |
|---|---|
| `SMTP_URL` | `smtp://[user:pass@]host[:port]` (STARTTLS used when offered and required off private addresses) or `smtps://...`; unset = `send()` throws "not configured" |
| `EMAIL_ALLOWED_FROM_DOMAINS` | comma list of sender domains the platform is set up to send as (SPF/DKIM); a worker cannot send as any other domain |
| `EMAIL_ALLOW_ANY_FROM=1` | local development only: any sender domain |
| `EMAIL_DAILY_LIMIT` | recipients per tenant per UTC day, default 100 |

`SMTP_URL=smtp://127.0.0.1:1025` is Paddock's mail catcher locally. There is no receiving side: the `email()` handler of Email Routing is not invoked.

Sample: `examples/send-email`, `sh scripts/try-email.sh`. Tests: `go test ./email` (against a stdlib fake SMTP server).
