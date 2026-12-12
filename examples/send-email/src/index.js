import { EmailMessage } from "cloudflare:email";

// GET /simple -> env.EMAIL.send({ from, to, subject, text, html }); GET /raw -> an EmailMessage
// with hand-written MIME. Locally the operator's SMTP server is Paddock's mail catcher.
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("send-email: an example dply base worker.\n\nGET /simple -> env.EMAIL.send({ from, to, subject, text, html }); GET /raw -> an EmailMessage\nwith hand-written MIME. Locally the operator's SMTP server is Paddock's mail catcher.\n");
    const url = new URL(req.url);
    // optional ?to=&subject=&text= (the page's form); the defaults keep GET /simple working as before
    const to = url.searchParams.get("to") ?? "you@example.org";
    const subject = url.searchParams.get("subject") ?? "Hello from a worker";
    const text = url.searchParams.get("text") ?? "This message was sent by a Worker through the send_email binding.";
    if (/[\r\n<>\s,;]/.test(to) || /[\r\n]/.test(subject)) return new Response("bad to or subject\n", { status: 400 });
    if (url.pathname === "/simple") {
      const r = await env.EMAIL.send({
        from: { email: "hello@example.com", name: "dply base" },
        to: [to],
        subject,
        text,
        html: `<p>${text.replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[c])}</p>`,
      });
      return Response.json(r);
    }
    if (url.pathname === "/raw") {
      const body = text.replace(/\r?\n/g, "\r\n");
      const raw = `From: hello@example.com\r\nTo: ${to}\r\nSubject: ${subject}\r\nMessage-ID: <raw-${Date.now()}@example.com>\r\n\r\n${body}\r\n`;
      return Response.json(await env.EMAIL.send(new EmailMessage("hello@example.com", to, raw)));
    }
    return new Response("not found\n", { status: 404 });
  },
};
