import { EmailMessage } from "cloudflare:email";

// GET /simple -> env.EMAIL.send({ from, to, subject, text, html }); GET /raw -> an EmailMessage
// with hand-written MIME. Locally the operator's SMTP server is Paddock's mail catcher.
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("send-email: an example dply base worker.\n\nGET /simple -> env.EMAIL.send({ from, to, subject, text, html }); GET /raw -> an EmailMessage\nwith hand-written MIME. Locally the operator's SMTP server is Paddock's mail catcher.\n");
    const url = new URL(req.url);
    if (url.pathname === "/simple") {
      const r = await env.EMAIL.send({
        from: { email: "hello@example.com", name: "dply base" },
        to: ["you@example.org"],
        subject: "Hello from a worker",
        text: "This message was sent by a Worker through the send_email binding.",
        html: "<p>This message was sent by a <b>Worker</b> through the <code>send_email</code> binding.</p>",
      });
      return Response.json(r);
    }
    if (url.pathname === "/raw") {
      const raw = "From: hello@example.com\r\nTo: you@example.org\r\nSubject: Raw MIME\r\nMessage-ID: <raw-1@example.com>\r\n\r\nSent as a hand-written message.\r\n";
      return Response.json(await env.EMAIL.send(new EmailMessage("hello@example.com", "you@example.org", raw)));
    }
    return new Response("not found\n", { status: 404 });
  },
};
