// Package workerd renders a workerd capnp config for one worker.
package workerd

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"

	"github.com/dply-io/workerkit/config"
)

// Params is everything the config needs besides the wrangler file.
type Params struct {
	Config        *config.Config
	Script        string            // file name of the bundled ES module, next to the config
	Wasm          []string          // precompiled WebAssembly modules next to the config, importable as "./<file>"
	Listen        string            // 127.0.0.1:port workerd serves HTTP on
	Gateway       string            // host:port of the binding gateway (KV, ...)
	Token         string            // tenant bearer token workerd injects on every gateway call
	Name          string            // deploy name: identifies the worker to the alarm gateway
	DataDir       string            // absolute directory for Durable Object storage (survives redeploys)
	Hyperdrive    map[string]string // binding -> connection string (postgres:// or mysql://)
	Guard         *HyperdriveGuard  // which database addresses Hyperdrive may reach; nil = anything (local development only)
	Nonce         string            // returned in X-Dply-Pod on every response, so the host knows whose address it has
	Internal      string            // secret the host sends to the entry worker's /__dply/ routes
	Secrets       map[string]string // extra text bindings, never logged
	LocalOutbound bool              // let fetch() reach loopback and private addresses (WORKERKIT_LOCAL_OUTBOUND=1): local development and tests only
	Metadata      map[string]string // version metadata (id, tag, timestamp), bound under Config.VersionBinding
}

// Render returns the config text. It contains the token and secrets: write it 0600.
func Render(p Params) string {
	var b strings.Builder
	b.WriteString("using Workerd = import \"/workerd/workerd.capnp\";\nconst config :Workerd.Config = (\n  services = [\n")
	fmt.Fprintf(&b, "    (name = \"user\", worker = (\n      modules = [%s],\n      compatibilityDate = %s,\n", p.modules(), q(p.Config.CompatDate))
	var flags []string
	if p.Config.CompatDate < "2025-11-17" { // ctx.exports is on by default from that date, and the flag is then refused
		flags = append(flags, "enable_ctx_exports")
	}
	flags = append(flags, p.Config.CompatFlags...)
	if len(p.Config.TailConsumers) > 0 {
		flags = append(flags, "nodejs_als") // per-request log collection for tail events
	}
	fl := make([]string, len(flags))
	for i, f := range flags {
		fl[i] = q(f)
	}
	fmt.Fprintf(&b, "      compatibilityFlags = [%s],\n", strings.Join(fl, ", "))
	if len(p.Config.DO) > 0 {
		var ns []string
		for _, d := range p.Config.DO {
			ns = append(ns, fmt.Sprintf("(className = %s, uniqueKey = %s, enableSql = %t)", q(d.Class), q(p.Config.Name+"-"+d.Class), d.SQL))
		}
		fmt.Fprintf(&b, "      durableObjectNamespaces = [%s],\n      durableObjectStorage = (localDisk = \"do-disk\"),\n", strings.Join(ns, ", "))
	}
	if p.LocalOutbound {
		b.WriteString("      globalOutbound = \"localnet\",\n")
	}
	b.WriteString("      cacheApiOutbound = \"cache\",\n      bindings = [\n")
	texts := map[string]string{}
	for k, v := range p.Config.Vars {
		texts[k] = v
	}
	for k, v := range p.Secrets {
		texts[k] = v
	}
	for k := range texts {
		if strings.HasPrefix(k, "__") { // host-internal entries (hyperdrive URLs) are not env bindings
			delete(texts, k)
		}
	}
	for _, k := range sorted(texts) {
		fmt.Fprintf(&b, "        (name = %s, text = %s),\n", q(k), q(texts[k]))
	}
	if len(p.Metadata) > 0 && p.Config.VersionBinding != "" {
		var kv []string
		for _, k := range sorted(p.Metadata) {
			kv = append(kv, fmt.Sprintf("%s:%s", q(k), q(p.Metadata[k])))
		}
		fmt.Fprintf(&b, "        (name = %s, json = %s),\n", q(p.Config.VersionBinding), q("{"+strings.Join(kv, ",")+"}"))
	}
	for i, kv := range p.Config.KV {
		fmt.Fprintf(&b, "        (name = %s, kvNamespace = \"kv%d\"),\n", q(kv.Binding), i)
	}
	if len(p.Config.DO) > 0 {
		b.WriteString("        (name = \"DPLY_ALARMS\", service = \"alarms\"),\n")
	}
	for _, d := range p.Config.DO {
		for _, name := range d.Bindings {
			fmt.Fprintf(&b, "        (name = %s, durableObjectNamespace = %s),\n", q(name), q(d.Class))
		}
	}
	for i, sv := range p.Config.Services {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-svc\", innerBindings = [(name = \"gw\", service = \"svc%d\")])),\n", q(sv.Binding), i)
	}
	if a := p.Config.Assets; a != nil && a.Binding != "" {
		fmt.Fprintf(&b, "        (name = %s, service = \"assets\"),\n", q(a.Binding))
	}
	for i, r := range p.Config.RateLimits {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-ratelimit\", innerBindings = [(name = \"gw\", service = \"rl%d\")])),\n", q(r.Name), i)
	}
	for i, wf := range p.Config.Workflows {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-workflow\", innerBindings = [(name = \"gw\", service = \"wf%d\")])),\n", q(wf.Binding), i)
	}
	for i, d := range p.Config.Dispatch {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-dispatch\", innerBindings = [(name = \"gw\", service = \"dsp%d\")])),\n", q(d.Binding), i)
	}
	for i, ss := range p.Config.SecretsStore {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-secretsstore\", innerBindings = [(name = \"gw\", service = \"ss%d\")])),\n", q(ss.Binding), i)
	}
	for _, u := range p.Config.Unsupported {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-unsupported\", innerBindings = [(name = \"kind\", text = %s)])),\n", q(u.Binding), q(u.Kind))
	}
	for _, l := range p.Config.WorkerLoaders {
		fmt.Fprintf(&b, "        (name = %s, workerLoader = (id = %s)),\n", q(l), q(p.Name+"/"+l))
	}
	for _, e := range p.Config.UnsafeEval {
		fmt.Fprintf(&b, "        (name = %s, unsafeEval = void),\n", q(e))
	}
	for i, a := range p.Config.Analytics {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-analytics\", innerBindings = [(name = \"gw\", service = \"ae%d\")])),\n", q(a.Binding), i)
	}
	if p.Config.Browser != "" {
		fmt.Fprintf(&b, "        (name = %s, service = \"browser\"),\n", q(p.Config.Browser))
	}
	for i, se := range p.Config.SendEmail {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-email\", innerBindings = [(name = \"gw\", service = \"email%d\")])),\n", q(se.Name), i)
	}
	if p.Config.AI != "" {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"dply-ai\", innerBindings = [(name = \"gw\", service = \"ai\")])),\n", q(p.Config.AI))
	}
	if len(p.Config.TailConsumers) > 0 {
		b.WriteString("        (name = \"DPLY_TAIL\", service = \"tail\"),\n")
	}
	if len(p.Config.Workflows) > 0 {
		b.WriteString("        (name = \"DPLY_WF\", service = \"wfrun\"),\n")
	}
	hdServices := ""
	for i, hd := range p.Config.Hyperdrive {
		bind, svc, err := hyperdrive(hd.Binding, fmt.Sprintf("hd%d", i), p.Hyperdrive[hd.Binding], p.Guard)
		if err != nil { // no usable connection string: the binding exists but fails when used
			bind = fmt.Sprintf("        (name = %s, text = %s),\n", q(hd.Binding), q("hyperdrive "+hd.Binding+" is not configured: "+err.Error()))
		}
		b.WriteString(bind)
		hdServices += svc
	}
	for i, qp := range p.Config.QueueProducers {
		fmt.Fprintf(&b, "        (name = %s, queue = \"q%d\"),\n", q(qp.Binding), i)
	}
	for i, r := range p.Config.R2 {
		fmt.Fprintf(&b, "        (name = %s, r2Bucket = \"r2%d\"),\n", q(r.Binding), i)
	}
	for i, d := range p.Config.D1 {
		fmt.Fprintf(&b, "        (name = %s, wrapped = (moduleName = \"cloudflare-internal:d1-api\", innerBindings = [(name = \"fetcher\", service = \"d1%d\")])),\n", q(d.Binding), i)
	}
	b.WriteString("      ],\n    )),\n")
	for i, kv := range p.Config.KV {
		b.WriteString(p.gateway(fmt.Sprintf("kv%d", i), "kv", "X-Namespace", kv.ID))
	}
	for i, sv := range p.Config.Services {
		// The entrypoint and props are the binding's config, injected here (the caller's isolate cannot
		// alter an injected header) and applied by the host; the stub's request body never carries them.
		cfg, _ := json.Marshal(map[string]any{"entrypoint": sv.Entrypoint, "props": sv.Props})
		b.WriteString(p.gatewayWith(fmt.Sprintf("svc%d", i), "service", [][2]string{{"X-Service-Target", sv.Service}, {"X-Service-Cfg", base64.StdEncoding.EncodeToString(cfg)}}))
	}
	b.WriteString(hdServices)
	b.WriteString(p.gatewayWith("cache", "cache", nil))
	if len(p.Config.TailConsumers) > 0 {
		b.WriteString(p.gatewayWith("tail", "tail", [][2]string{{"X-Worker-Name", p.Name}, {"X-Consumers", strings.Join(p.Config.TailConsumers, ",")}}))
	}
	for i, se := range p.Config.SendEmail {
		b.WriteString(p.gatewayWith(fmt.Sprintf("email%d", i), "email", [][2]string{{"X-Dest", se.Destination}, {"X-Allowed-Dest", strings.Join(se.AllowedDest, ",")}, {"X-Allowed-Sender", strings.Join(se.AllowedFrom, ",")}}))
	}
	for i, d := range p.Config.Dispatch {
		b.WriteString(p.gatewayWith(fmt.Sprintf("dsp%d", i), "dispatch", [][2]string{{"X-Namespace", d.Namespace}}))
	}
	for i, ss := range p.Config.SecretsStore {
		b.WriteString(p.gatewayWith(fmt.Sprintf("ss%d", i), "secretsstore", [][2]string{{"X-Store", ss.Store}, {"X-Secret-Name", ss.Name}}))
	}
	for i, a := range p.Config.Analytics {
		b.WriteString(p.gatewayWith(fmt.Sprintf("ae%d", i), "analytics", [][2]string{{"X-Dataset", a.Dataset}}))
	}
	if p.Config.Browser != "" {
		b.WriteString(p.gatewayWith("browser", "browser", nil))
	}
	if p.Config.AI != "" {
		b.WriteString(p.gatewayWith("ai", "ai", nil))
	}
	for i, wf := range p.Config.Workflows {
		b.WriteString(p.gatewayWith(fmt.Sprintf("wf%d", i), "workflow", [][2]string{{"X-Workflow", wf.Name}, {"X-Class", wf.Class}, {"X-Worker-Name", p.Name}}))
	}
	if len(p.Config.Workflows) > 0 {
		b.WriteString(p.gatewayWith("wfrun", "workflow", [][2]string{{"X-Worker-Name", p.Name}}))
	}
	for i, r := range p.Config.RateLimits {
		b.WriteString(p.gatewayWith(fmt.Sprintf("rl%d", i), "ratelimit", [][2]string{{"X-Namespace", r.Namespace}, {"X-Limit", fmt.Sprint(r.Limit)}, {"X-Period", fmt.Sprint(r.Period)}}))
	}
	if a := p.Config.Assets; a != nil && a.Binding != "" {
		b.WriteString(p.gateway("assets", "assets", "X-Worker-Name", p.Name))
	}
	if len(p.Config.DO) > 0 {
		b.WriteString(p.gateway("alarms", "alarms", "X-Worker-Name", p.Name))
	}
	for i, qp := range p.Config.QueueProducers {
		b.WriteString(p.gateway(fmt.Sprintf("q%d", i), "queue", "X-Queue", qp.Queue))
	}
	for i, d := range p.Config.D1 {
		b.WriteString(p.gateway(fmt.Sprintf("d1%d", i), "d1", "X-Database", d.ID))
	}
	for i, r := range p.Config.R2 {
		b.WriteString(p.gateway(fmt.Sprintf("r2%d", i), "r2", "X-Bucket", r.Bucket))
	}
	if len(p.Config.DO) > 0 {
		fmt.Fprintf(&b, "    (name = \"do-disk\", disk = (path = %s, writable = true)),\n", q(p.DataDir))
	}
	fmt.Fprintf(&b, "    (name = \"main\", worker = (\n      modules = [(name = \"entry\", esModule = embed \"entry.js\")],\n      compatibilityDate = %s,\n      compatibilityFlags = [\"service_binding_extra_handlers\"],\n      bindings = [(name = \"USER\", service = \"user\"), (name = \"DPLY_INTERNAL\", text = %s), (name = \"DPLY_NONCE\", text = %s)],\n    )),\n", q(p.Config.CompatDate), q(p.Internal), q(p.Nonce))
	if p.LocalOutbound {
		b.WriteString("    (name = \"localnet\", network = (allow = [\"public\", \"private\", \"local\"], tlsOptions = (trustBrowserCas = true))),\n")
	}
	b.WriteString("  ],\n")
	if files := ExtensionFiles(p.Config); len(files) > 0 { // wrapped bindings name internal extension modules
		var mods []string
		for _, f := range sortedKeys(files) {
			mods = append(mods, fmt.Sprintf("(name = %s, internal = true, esModule = embed %s)", q(moduleName(f)), q(f)))
		}
		fmt.Fprintf(&b, "  extensions = [(modules = [%s])],\n", strings.Join(mods, ", "))
	}
	fmt.Fprintf(&b, "  sockets = [(name = \"http\", address = %s, http = (), service = \"main\")],\n);\n", q(p.Listen))
	return b.String()
}

// modules lists the user worker's modules. With Durable Objects the first one is a
// generated wrapper (WrapperJS) that reports alarm times to the host and re-exports
// everything from the user's script.
func (p Params) modules() string {
	m := "(name = \"dply-wrap.js\", esModule = embed \"dply-wrap.js\"), " + fmt.Sprintf("(name = \"worker.js\", esModule = embed %s)", q(p.Script))
	for _, f := range p.Wasm {
		m += fmt.Sprintf(", (name = %s, wasm = embed %s)", q(f), q(f))
	}
	return m
}

// ExtensionFiles returns the internal modules (file name -> source) this config's wrapped
// bindings need; the host writes them next to the config.
func ExtensionFiles(c *config.Config) map[string]string {
	out := map[string]string{"cloudflare-internal-email.js": EmailModuleJS} // `import { EmailMessage } from "cloudflare:email"`
	if len(c.Services) > 0 {
		out["dply-svc.js"] = SvcJS
	}
	if len(c.RateLimits) > 0 {
		out["dply-ratelimit.js"] = RateLimitJS
	}
	if len(c.Workflows) > 0 {
		out["dply-workflow.js"] = WorkflowJS
	}
	if c.AI != "" {
		out["dply-ai.js"] = AIJS
	}
	if len(c.SendEmail) > 0 {
		out["dply-email.js"] = EmailJS
	}
	if len(c.Analytics) > 0 {
		out["dply-analytics.js"] = AnalyticsJS
	}
	if len(c.Unsupported) > 0 {
		out["dply-unsupported.js"] = UnsupportedJS
	}
	if len(c.SecretsStore) > 0 {
		out["dply-secretsstore.js"] = SecretsStoreJS
	}
	if len(c.Dispatch) > 0 {
		out["dply-dispatch.js"] = DispatchJS
	}
	return out
}

// moduleName is the import name of an extension file: its file name without .js, except for
// the one that stands in for workerd's own cloudflare-internal:email.
func moduleName(file string) string {
	if file == "cloudflare-internal-email.js" {
		return "cloudflare-internal:email"
	}
	return strings.TrimSuffix(file, ".js")
}

func sortedKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// RateLimitJS is the internal module behind a ratelimits binding: limit({key}) asks the
// gateway, which counts per key in a fixed window.
const RateLimitJS = `export default function (env) {
  // the class name is what typed SDKs (workers-rs) check before they accept the binding
  return new (class Ratelimit {
    async limit(opts) {
      if (!opts || typeof opts.key !== "string") throw new TypeError("limit() needs { key: string }");
      const res = await env.gw.fetch("http://rl/limit", { method: "POST", body: JSON.stringify({ key: opts.key }) });
      if (!res.ok) throw new Error("rate limit service: " + res.status);
      return { success: (await res.json()).success };
    }
  })();
}
`

// gatewayWith is gateway with several injected identity headers.
func (p Params) gatewayWith(name, kind string, hdrs [][2]string) string {
	var hs []string
	for _, h := range hdrs {
		hs = append(hs, fmt.Sprintf("(name = %s, value = %s)", q(h[0]), q(h[1])))
	}
	return fmt.Sprintf("    (name = %s, external = (address = %s, http = (injectRequestHeaders = [(name = \"Authorization\", value = %s), (name = \"X-Binding\", value = %s), %s]))),\n",
		q(name), q(p.Gateway), q("Bearer "+p.Token), q(kind), strings.Join(hs, ", "))
}

// gateway renders the external service one binding talks to: the gateway address plus the
// headers workerd injects (tenant token, binding kind, and the binding's resource id).
func (p Params) gateway(name, kind, idHeader, id string) string {
	return fmt.Sprintf("    (name = %s, external = (address = %s, http = (injectRequestHeaders = [(name = \"Authorization\", value = %s), (name = \"X-Binding\", value = %s), (name = %s, value = %s)]))),\n",
		q(name), q(p.Gateway), q("Bearer "+p.Token), q(kind), q(idHeader), q(id))
}

// hyperdrive renders one Hyperdrive binding and the TCP service behind it. workerd gives
// the worker env.NAME.connectionString (a placeholder host) and routes connect() calls to
// that host to the service, which dials the real database. TLS is used unless
// sslmode=disable or the host is a loopback or private address.
func hyperdrive(binding, svc, conn string, guard *HyperdriveGuard) (bind, service string, err error) {
	u, err := url.Parse(conn)
	if err != nil || conn == "" {
		return "", "", fmt.Errorf("no connection string")
	}
	scheme := strings.TrimSuffix(u.Scheme, ":")
	port := u.Port()
	switch scheme {
	case "postgres", "postgresql":
		scheme = "postgresql"
		if port == "" {
			port = "5432"
		}
	case "mysql":
		if port == "" {
			port = "3306"
		}
	default:
		return "", "", fmt.Errorf("only postgres:// and mysql:// are supported")
	}
	pw, _ := u.User.Password()
	db := strings.TrimPrefix(u.Path, "/")
	if u.Hostname() == "" || u.User.Username() == "" || db == "" {
		return "", "", fmt.Errorf("the connection string needs user, host and database")
	}
	tls := ""
	if mode := u.Query().Get("sslmode"); mode != "disable" && !privateHost(u.Hostname()) || mode == "require" || mode == "verify-ca" || mode == "verify-full" {
		tls = fmt.Sprintf(", tlsOptions = (trustBrowserCas = true), certificateHost = %s", q(u.Hostname()))
	}
	bind = fmt.Sprintf("        (name = %s, hyperdrive = (designator = %s, database = %s, user = %s, password = %s, scheme = %s)),\n",
		q(binding), q(svc), q(db), q(u.User.Username()), q(pw), q(scheme))
	addr := net.JoinHostPort(u.Hostname(), port)
	if guard != nil { // connect to the address that was checked, not to a name resolved again later
		ip, err := guard.Check(u.Hostname(), port)
		if err != nil {
			return "", "", err
		}
		addr = net.JoinHostPort(ip, port)
	}
	service = fmt.Sprintf("    (name = %s, external = (address = %s, tcp = (%s))),\n", q(svc), q(addr), strings.TrimPrefix(tls, ", "))
	return bind, service, nil
}

func privateHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

// q quotes a string as a capnp text literal.
func q(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func sorted(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// SerJS encodes RPC arguments and results: JSON plus tagged Date, bytes, undefined, Map, Set,
// bigint and Error. It is shared by the callee wrapper and the caller stub.
const SerJS = `const enc = (v) => {
  if (v === undefined) return { $: "undef" };
  if (v instanceof Date) return { $: "date", v: v.getTime() };
  if (v instanceof ArrayBuffer) v = new Uint8Array(v);
  if (ArrayBuffer.isView(v)) return { $: "bytes", v: btoa(String.fromCharCode(...new Uint8Array(v.buffer, v.byteOffset, v.byteLength))) };
  if (typeof v === "bigint") return { $: "bigint", v: v.toString() };
  if (v instanceof Map) return { $: "map", v: [...v].map(([k, x]) => [enc(k), enc(x)]) };
  if (v instanceof Set) return { $: "set", v: [...v].map(enc) };
  if (v instanceof Error) return { $: "error", name: v.name, message: v.message };
  if (Array.isArray(v)) return v.map(enc);
  if (v && typeof v === "object") return { $: "obj", v: Object.fromEntries(Object.entries(v).map(([k, x]) => [k, enc(x)])) };
  if (typeof v === "function" || typeof v === "symbol") throw new TypeError("functions and stubs cannot be passed over a service binding on dply base");
  return v;
};
const dec = (v) => {
  if (Array.isArray(v)) return v.map(dec);
  if (v && typeof v === "object") {
    switch (v.$) {
      case "undef": return undefined;
      case "date": return new Date(v.v);
      case "bytes": return Uint8Array.from(atob(v.v), (c) => c.charCodeAt(0));
      case "bigint": return BigInt(v.v);
      case "map": return new Map(v.v.map(([k, x]) => [dec(k), dec(x)]));
      case "set": return new Set(v.v.map(dec));
      case "error": { const e = new Error(v.message); e.name = v.name; return e; }
      case "obj": return Object.fromEntries(Object.entries(v.v).map(([k, x]) => [k, dec(x)]));
    }
  }
  return v;
};
`

// SvcJS is the internal module behind a services binding: a stub whose fetch() goes to
// the target worker and whose other properties are RPC methods.
const SvcJS = SerJS + `export default function (env) {
  const rpc = async (method, args) => {
    const res = await env.gw.fetch("http://dply/__rpc", { method: "POST", body: JSON.stringify({ method, args: args.map(enc) }) });
    const out = await res.json();
    if (out.error) throw dec(out.error);
    return dec(out.result);
  };
  class Fetcher {} // typed SDKs (workers-rs) check the class name
  return new Proxy(new Fetcher(), {
    get(_, p) {
      if (p === "constructor") return Fetcher;
      if (typeof p !== "string" || p === "then") return undefined;
      if (p === "fetch") return (input, init) => env.gw.fetch(input, init);
      return (...args) => rpc(p, args);
    },
  });
}
`

// DispatchJS is the module behind a dispatch_namespaces binding: get(name) is a stub of the
// worker "<namespace>--<name>", with fetch and RPC methods like a service binding.
const DispatchJS = SerJS + `export default function (env) {
  const stub = (name) => {
    const hdr = { "X-Dispatch-Name": name };
    const rpc = async (method, args) => {
      const res = await env.gw.fetch("http://dispatch/__rpc", { method: "POST", headers: hdr, body: JSON.stringify({ method, args: args.map(enc) }) });
      const out = await res.json();
      if (out.error) throw dec(out.error);
      return dec(out.result);
    };
    return new Proxy({}, {
      get(_, p) {
        if (typeof p !== "string" || p === "then") return undefined;
        if (p === "fetch") return async (input, init) => {
          const req = new Request(input, init);
          req.headers.set("X-Dispatch-Name", name);
          const res = await env.gw.fetch(req);
          if (res.status === 404 && res.headers.get("X-Dispatch-Missing")) throw new Error("Worker not found.");
          return res;
        };
        return (...args) => rpc(p, args);
      },
    });
  };
  return new (class DynamicDispatcher { // the class name is what typed SDKs (workers-rs) check
    get(name) { return stub(name); }
  })();
}
`

// SecretsStoreJS is the module behind a secrets_store_secrets binding: get() reads the secret
// from the host at call time, so a rotated value applies without a restart.
const SecretsStoreJS = `export default function (env) {
  // a real secrets-store binding is a Fetcher; typed SDKs (workers-rs) check the class name
  return new (class Fetcher {
    async get() {
      const res = await env.gw.fetch("http://ss/get");
      if (!res.ok) throw new Error(res.status === 404 ? "secret not found in the store" : "secrets store error " + res.status);
      return await res.text();
    }
  })();
}
`

// UnsupportedJS is the module behind bindings of products dply base does not have: the worker
// loads, and any use throws a clear error.
const UnsupportedJS = `export default function (env) {
  const fail = () => { throw new Error(env.kind + " is not supported on dply base"); };
  return new Proxy({}, { get: (_, p) => (p === "then" || typeof p === "symbol" ? undefined : fail) });
}
`

// AnalyticsJS is the internal module behind an analytics_engine_datasets binding:
// writeDataPoint({indexes, blobs, doubles}) returns at once and the point is sent in the
// background (waitUntil), batched per tick.
const AnalyticsJS = `export default function (env) {
  let buf = [];
  const flush = () => {
    const points = buf;
    buf = [];
    const p = env.gw.fetch("http://ae/write", { method: "POST", body: JSON.stringify(points) }).then((r) => r.arrayBuffer()).catch(() => {});
    try { globalThis.__dplyWaitUntil(p); } catch {} // the wrapper puts waitUntil there: internal modules cannot import it
  };
  const text = (b) => (b === null || b === undefined ? null : typeof b === "string" ? b : new TextDecoder().decode(b));
  return {
    writeDataPoint(ev = {}) {
      if (buf.length === 0) queueMicrotask(flush);
      buf.push({ indexes: ev.indexes?.map(text) ?? [], blobs: ev.blobs?.map(text) ?? [], doubles: (ev.doubles ?? []).map(Number) });
    },
  };
}
`

// EmailModuleJS stands in for workerd's cloudflare-internal:email so that
// `import { EmailMessage } from "cloudflare:email"` works.
const EmailModuleJS = `export class EmailMessage {
  constructor(from, to, raw) {
    this.from = from;
    this.to = to;
    this.raw = raw;
  }
}
export default { EmailMessage };
`

// EmailJS is the internal module behind a send_email binding: send() takes an EmailMessage
// (raw MIME) or an object {from, to, cc, bcc, replyTo, subject, text, html, headers}.
const EmailJS = `const addr = (a) => (typeof a === "string" ? { email: a, name: "" } : { email: a.email ?? a.address, name: a.name ?? "" });
const list = (v) => (v === undefined ? [] : (Array.isArray(v) ? v : [v]).map(addr));
export default function (env) {
  return {
    async send(m) {
      let payload;
      if (m && typeof m.from === "string" && typeof m.to === "string" && m.raw !== undefined) {
        const raw = typeof m.raw === "string" ? m.raw : await new Response(m.raw).text();
        payload = { from: addr(m.from), to: [addr(m.to)], raw };
      } else if (m && m.from !== undefined && m.to !== undefined) {
        payload = { from: addr(m.from), to: list(m.to), cc: list(m.cc), bcc: list(m.bcc), replyTo: m.replyTo ? addr(m.replyTo) : undefined, subject: m.subject ?? "", text: m.text, html: m.html, headers: m.headers };
      } else {
        throw new TypeError("send() takes an EmailMessage or { from, to, subject, text|html }");
      }
      const res = await env.gw.fetch("http://email/send", { method: "POST", body: JSON.stringify(payload) });
      if (!res.ok) {
        const text = (await res.text()).trim();
        throw new Error(res.status === 404 && text === "unknown binding" ? "send_email is not configured on this dply base (the operator sets SMTP_URL)" : text || "email error " + res.status);
      }
      return await res.json();
    },
  };
}
`

// AIJS is the internal module behind the ai binding: run(model, inputs, options) goes to the
// gateway, which talks to the operator's OpenAI-compatible endpoint.
const AIJS = `export default function (env) {
  return new (class Ai { // the class name is what typed SDKs (workers-rs) check
    async run(model, inputs, options) {
      const res = await env.gw.fetch("http://ai/run", { method: "POST", body: JSON.stringify({ model, inputs: inputs ?? {}, options: options ?? {} }) });
      if (!res.ok) {
        const text = (await res.text()).trim();
        throw new Error(res.status === 404 && text === "unknown binding" ? "Workers AI is not configured on this dply base (the operator sets AI_BASE_URL)" : text || "Workers AI error " + res.status);
      }
      return inputs?.stream ? res.body : await res.json();
    }
    async models() { return []; }
    gateway() { throw new Error("AI Gateway is not supported on dply base"); }
    autorag() { throw new Error("AutoRAG / AI Search is not supported on dply base"); }
  })();
}
`

// WorkflowJS is the internal module behind a workflows binding: create, createBatch and get
// return instances with status, pause, resume, terminate, restart and sendEvent.
const WorkflowJS = SerJS + `export default function (env) {
  const call = async (path, body) => {
    const res = await env.gw.fetch("http://wf" + path, { method: "POST", body: JSON.stringify(body ?? {}) });
    const out = await res.json();
    if (!res.ok) throw new Error(out.error ?? "workflow service error " + res.status);
    return out;
  };
  const status = (v) => ({ status: v.status, error: v.error, output: v.output === undefined ? undefined : dec(v.output) });
  const instance = (id) => ({
    id,
    status: async () => status(await call("/get", { id })),
    pause: async () => { await call("/pause", { id }); },
    resume: async () => { await call("/resume", { id }); },
    terminate: async () => { await call("/terminate", { id }); },
    restart: async () => { await call("/restart", { id }); },
    sendEvent: async ({ type, payload }) => { await call("/sendEvent", { id, event: { type, payload: enc(payload) } }); },
  });
  return {
    create: async (opts = {}) => instance((await call("/create", { id: opts.id, params: opts.params === undefined ? undefined : enc(opts.params) })).id),
    createBatch: async (batch) => (await call("/createBatch", { batch: batch.map((o) => ({ id: o.id, params: o.params === undefined ? undefined : enc(o.params) })) })).ids.map(instance),
    get: async (id) => { await call("/get", { id }); return instance(id); },
  };
}
`

// WorkflowRunnerJS runs one drive of a workflow instance inside the user's isolate: it
// replays the class's run() against the stored step results, so a step that finished
// earlier returns its saved value and the first unfinished one runs for real. A sleep, a
// retry delay or an event wait suspends the run (the engine re-drives it when due).
const WorkflowRunnerJS = `class Suspend { constructor(until, reason) { this.until = until; this.reason = reason; } }
class Abort {}
const UNITS = { millisecond: 1, second: 1000, minute: 60000, hour: 3600000, day: 86400000, week: 604800000, month: 2592000000, year: 31536000000 };
const parseDur = (d) => {
  if (typeof d === "number") return d;
  const m = /^\s*(\d+(?:\.\d+)?)\s*(millisecond|second|minute|hour|day|week|month|year)s?\s*$/i.exec(String(d));
  if (!m) throw new Error("bad duration " + d);
  return Number(m[1]) * UNITS[m[2].toLowerCase()];
};
const errInfo = (e) => ({ name: e?.name ?? "Error", message: String(e?.message ?? e) });
const errFrom = (i) => { const e = new Error(i.message); e.name = i.name; return e; };
async function runWorkflow(req, env, ctx) {
  const { workflow, id, class: cls } = await req.json();
  const gw = async (path, body) => (await env.DPLY_WF.fetch("http://wf" + path, { method: "POST", body: JSON.stringify({ workflow, id, ...body }) })).json();
  const inst = await gw("/run/load");
  if (inst.error) return Response.json({ ok: false });
  const Cls = U[cls];
  if (typeof Cls !== "function") {
    await gw("/run/finish", { error: { name: "Error", message: "workflow class " + cls + " is not exported by the worker" } });
    return Response.json({ ok: true });
  }
  const steps = inst.steps || {};
  const events = inst.events || [];
  const save = async (name, step, consume) => {
    steps[name] = step;
    const { status } = await gw("/run/step", { name, step, consume });
    if (status === "terminated") throw new Abort();
    if (status === "paused") throw new Suspend(0);
  };
  const timeoutIn = (ms, p) => new Promise((resolve, reject) => {
    const t = setTimeout(() => reject(new Error("step timed out after " + ms + " ms")), ms);
    p.then((v) => { clearTimeout(t); resolve(v); }, (e) => { clearTimeout(t); reject(e); });
  });
  const step = {
    async do(name, a, b) {
      const cfg = typeof a === "function" ? {} : a ?? {};
      const cb = typeof a === "function" ? a : b;
      const s = steps[name];
      if (s?.status === "done") return dec(s.result);
      if (s?.status === "failed") throw errFrom(s.error);
      const limit = cfg.retries?.limit ?? 5;
      const delay = parseDur(cfg.retries?.delay ?? "10 seconds");
      const backoff = cfg.retries?.backoff ?? "exponential";
      const timeout = parseDur(cfg.timeout ?? "10 minutes");
      let attempts = s?.attempts ?? 0;
      if (s?.status === "retrying" && s.until > Date.now()) throw new Suspend(s.until);
      for (;;) {
        attempts++;
        try {
          const result = await timeoutIn(timeout, Promise.resolve(cb({ attempt: attempts })));
          await save(name, { status: "done", result: enc(result), attempts });
          return result;
        } catch (e) {
          if (e instanceof Suspend || e instanceof Abort) throw e;
          if (e?.name === "NonRetryableError" || attempts > limit) {
            await save(name, { status: "failed", error: errInfo(e), attempts });
            throw e;
          }
          const wait = backoff === "constant" ? delay : backoff === "linear" ? delay * attempts : delay * 2 ** (attempts - 1);
          await save(name, { status: "retrying", attempts, until: Date.now() + wait });
          if (wait > 5000) throw new Suspend(Date.now() + wait);
          await new Promise((r) => setTimeout(r, wait));
        }
      }
    },
    async sleep(name, dur) { return this.sleepUntil(name, null, parseDur(dur)); },
    async sleepUntil(name, ts, dur) {
      const s = steps[name];
      if (s?.status === "done") return;
      const until = s?.until ?? (ts === null ? Date.now() + dur : ts instanceof Date ? ts.getTime() : Number(ts));
      if (!s) await save(name, { status: "sleeping", until });
      if (until <= Date.now()) return save(name, { status: "done", result: enc(null), until });
      throw new Suspend(until);
    },
    async waitForEvent(name, opts) {
      const s = steps[name];
      if (s?.status === "done") return dec(s.result);
      if (s?.status === "failed") throw errFrom(s.error);
      const i = events.findIndex((e) => e.type === opts.type);
      if (i >= 0) {
        const ev = events.splice(i, 1)[0];
        const res = { payload: dec(ev.payload), timestamp: new Date(ev.timestamp), type: ev.type };
        await save(name, { status: "done", result: enc(res) }, ev.type);
        return res;
      }
      const until = s?.until ?? Date.now() + parseDur(opts.timeout ?? "24 hours");
      if (!s) await save(name, { status: "waiting", until });
      if (until <= Date.now()) {
        const err = { name: "Error", message: "waitForEvent " + name + " timed out" };
        await save(name, { status: "failed", error: err });
        throw errFrom(err);
      }
      throw new Suspend(until, "event");
    },
  };
  try {
    const wf = new Cls(ctx, env);
    const output = await wf.run({ payload: dec(inst.params), timestamp: new Date(inst.created), instanceId: id }, step);
    await gw("/run/finish", { output: enc(output) });
  } catch (e) {
    if (e instanceof Suspend) await gw("/run/suspend", { until: e.until, name: e.reason });
    else if (!(e instanceof Abort)) await gw("/run/finish", { error: errInfo(e) });
  }
  return Response.json({ ok: true });
}
`

// tailPreamble defines traced(), which wraps every handler: with tail consumers it collects the
// invocation's console output and exceptions (per request, through AsyncLocalStorage) and sends
// one tail event to the host when the handler ends; without, it just calls the handler. It also
// defines runTail, which hands incoming events to the worker's own tail() handler.
func tailPreamble(tail bool) string {
	base := `async function runTail(req, env, ctx) {
  if (!has("tail")) return Response.json({ ok: true });
  const { events } = await req.json();
  await call("tail", events, env, ctx);
  return Response.json({ ok: true });
}
`
	if !tail {
		return base + "const traced = (env, kind, info, fn) => fn();\n"
	}
	return base + `import { AsyncLocalStorage } from "node:async_hooks";
const als = new AsyncLocalStorage();
const show = (x) => { if (typeof x === "string") return x; try { return JSON.stringify(x) ?? String(x); } catch { return String(x); } };
for (const level of ["debug", "log", "info", "warn", "error"]) {
  const orig = console[level].bind(console);
  console[level] = (...a) => { als.getStore()?.logs.push({ timestamp: Date.now(), level, message: a.map(show) }); orig(...a); };
}
async function traced(env, kind, info, fn) {
  const rec = { logs: [], exceptions: [] };
  const started = Date.now();
  let outcome = "ok", status;
  try {
    const out = await als.run(rec, fn);
    status = out?.status;
    return out;
  } catch (e) {
    outcome = "exception";
    rec.exceptions.push({ timestamp: Date.now(), name: e?.name ?? "Error", message: String(e?.message ?? e) });
    throw e;
  } finally {
    const ev = { outcome, eventTimestamp: started, event: kind === "fetch" ? { request: info.request, response: status === undefined ? undefined : { status } } : info, logs: rec.logs, exceptions: rec.exceptions, diagnosticsChannelEvents: [], truncated: false };
    try { globalThis.__dplyWaitUntil(env.DPLY_TAIL.fetch("http://tail/event", { method: "POST", body: JSON.stringify(ev) }).then((r) => r.arrayBuffer()).catch(() => {})); } catch {}
  }
}
`
}

// WrapperJS is the user worker's main module. It re-exports everything from the user's
// script and puts a default export in front of the user's: requests and events go to the
// user's handlers unchanged, and /__dply/rpc (reachable only through the entry worker,
// which checks the host's secret) runs a method of a (named) entrypoint with the caller's
// props. For Durable Object classes it also reports alarm times to the host so a sleeping
// worker is woken in time (workerd itself runs overdue alarms as soon as it starts).
func WrapperJS(classes []string, tail bool) string {
	var b strings.Builder
	b.WriteString(SerJS)
	b.WriteString(`import * as U from "worker.js";
import { waitUntil } from "cloudflare:workers";
globalThis.__dplyWaitUntil = waitUntil;
export * from "worker.js";
const D = U.default;
const isClass = typeof D === "function";
const has = (n) => (isClass ? typeof D.prototype?.[n] === "function" : typeof D?.[n] === "function");
const call = (n, arg, env, ctx) => (isClass ? new D(ctx, env)[n](arg) : D[n](arg, env, ctx));
const withProps = (ctx, props) => new Proxy(ctx, {
  get(t, p) {
    if (p === "props") return props;
    const v = Reflect.get(t, p, t);
    return typeof v === "function" ? v.bind(t) : v;
  },
});
const blocked = new Set(["constructor", "fetch", "queue", "scheduled", "email", "tail", "trace", "alarm", "connect"]);
async function rpc(req, env, ctx) {
  const { entrypoint, props, method, args } = await req.json();
  try {
    const Cls = entrypoint ? U[entrypoint] : isClass ? D : undefined;
    if (typeof Cls !== "function") throw new Error(entrypoint ? "no entrypoint " + entrypoint : "the worker's default export is not a WorkerEntrypoint class");
    if (typeof method !== "string" || blocked.has(method) || method.startsWith("_") || typeof Cls.prototype[method] !== "function") throw new Error("no method " + method);
    const target = new Cls(withProps(ctx, props), env);
    return Response.json({ result: enc(await target[method](...args.map(dec))) });
  } catch (e) {
    return Response.json({ error: enc(e instanceof Error ? e : new Error(String(e))) });
  }
}
` + WorkflowRunnerJS + tailPreamble(tail) + `export default {
  fetch(req, env, ctx) {
    const path = new URL(req.url).pathname;
    if (path === "/__dply/rpc") return rpc(req, env, ctx);
    if (path === "/__dply/workflow") return runWorkflow(req, env, ctx);
    if (path === "/__dply/tail") return runTail(req, env, ctx);
    return traced(env, "fetch", { request: { url: req.url, method: req.method } }, () => call("fetch", req, env, ctx));
  },
  ...(has("queue") && { queue: (batch, env, ctx) => traced(env, "queue", { queue: batch.queue, batchSize: batch.messages.length }, () => call("queue", batch, env, ctx)) }),
  ...(has("scheduled") && { scheduled: (ev, env, ctx) => traced(env, "scheduled", { cron: ev.cron, scheduledTime: ev.scheduledTime }, () => call("scheduled", ev, env, ctx)) }),
  ...(has("tail") && { tail: (ev, env, ctx) => call("tail", ev, env, ctx) }),
  ...(has("email") && { email: (m, env, ctx) => call("email", m, env, ctx) }),
};
`)
	if len(classes) > 0 {
		b.WriteString(`const report = (env, id, time) => env.DPLY_ALARMS.fetch("http://alarms/set", { method: "POST", body: JSON.stringify({ id, time }) }).catch(() => {});
const wrap = (state, env) => {
  const id = state.id.toString();
  const st = state.storage;
  const setAlarm = st.setAlarm.bind(st);
  const deleteAlarm = st.deleteAlarm.bind(st);
  // patched in place: classes extending DurableObject need the real state object, not a proxy
  st.setAlarm = async (time, o) => { await setAlarm(time, o); await report(env, id, time instanceof Date ? time.getTime() : Number(time)); };
  st.deleteAlarm = async (o) => { await deleteAlarm(o); await report(env, id, null); };
  return state;
};
`)
	}
	for _, c := range classes {
		fmt.Fprintf(&b, `export class %[1]s extends U.%[1]s {
  constructor(state, env) {
    super(wrap(state, env), env);
    this.__dplyEnv = env;
    this.__dplyId = state.id.toString();
  }
}
const %[1]sAlarm = U.%[1]s.prototype.alarm;
if (%[1]sAlarm) %[1]s.prototype.alarm = async function (...a) { await report(this.__dplyEnv, this.__dplyId, null); return %[1]sAlarm.apply(this, a); };
`, c)
	}
	return b.String()
}

// EntryJS is the tiny worker in front of the user's: it forwards requests to it and, for
// calls carrying the host's secret on /__dply/, runs its queue() and scheduled() handlers
// (workerd offers those only through a service binding).
const EntryJS = `const hex = (buf) => [...new Uint8Array(buf)].map((x) => x.toString(16).padStart(2, "0")).join("");
async function verify(secret, ts, path, body, sig) {
  if (!ts || !sig || Math.abs(Date.now() - Number(ts)) > 60000) return false;
  const key = await crypto.subtle.importKey("raw", new TextEncoder().encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const mac = hex(await crypto.subtle.sign("HMAC", key, new TextEncoder().encode(ts + "\n" + path + "\n" + body)));
  return mac.length === sig.length && mac.split("").reduce((d, c, i) => d | (c.charCodeAt(0) ^ sig.charCodeAt(i)), 0) === 0;
}
// every response says which worker instance produced it
function tag(res, env) {
  const headers = new Headers(res.headers);
  headers.set("x-dply-pod", env.DPLY_NONCE);
  if (res.webSocket) return new Response(null, { status: res.status, webSocket: res.webSocket, headers });
  return new Response(res.body, { status: res.status, statusText: res.statusText, headers });
}
// a throw in the user's worker still answers as this instance (else the host reads it as a wrong pod and kills a healthy worker)
export default {
  async fetch(req, env) {
    try { return await handle(req, env); } catch (e) { console.error(e && e.stack || e); return tag(new Response("worker threw an exception", { status: 500 }), env); }
  },
};
async function handle(req, env) {
  {
    const url = new URL(req.url);
    if (url.pathname.startsWith("/__dply/")) {
      const raw = await req.text();
      if (!(await verify(env.DPLY_INTERNAL, req.headers.get("x-dply-ts"), url.pathname, raw, req.headers.get("x-dply-sig")))) return tag(new Response("not found", { status: 404 }), env);
      const b = JSON.parse(raw);
      if (url.pathname === "/__dply/queue") {
        const unb64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0)).buffer;
        const messages = b.messages.map((m) => {
          const base = { id: m.id, timestamp: new Date(m.timestamp), attempts: m.attempts };
          if (m.contentType === "text") return { ...base, body: new TextDecoder().decode(unb64(m.body)) };
          if (m.contentType === "json") return { ...base, body: JSON.parse(new TextDecoder().decode(unb64(m.body))) };
          if (m.contentType === "bytes") return { ...base, body: unb64(m.body) };
          return { ...base, serializedBody: unb64(m.body) };
        });
        return tag(Response.json(await env.USER.queue(b.queue, messages)), env);
      }
      if (url.pathname === "/__dply/rpc" || url.pathname === "/__dply/workflow" || url.pathname === "/__dply/tail") {
        return tag(await env.USER.fetch("http://dply" + url.pathname, { method: "POST", body: raw }), env);
      }
      if (url.pathname === "/__dply/scheduled") {
        return tag(Response.json(await env.USER.scheduled({ cron: b.cron, scheduledTime: b.time })), env);
      }
      return tag(new Response("not found", { status: 404 }), env);
    }
    return tag(await env.USER.fetch(req), env);
  }
}
`
