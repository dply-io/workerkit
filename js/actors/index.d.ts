export class UserError extends Error {
  code: string;
  metadata?: unknown;
  constructor(message: string, opts?: { code?: string; metadata?: unknown });
}

export interface Conn<S = any> {
  readonly id: string;
  readonly params: any;
  state: S;
  readonly subs: string[];
  /** Sends an event to this connection, whether or not it subscribed. */
  send(event: string, ...args: any[]): void;
  close(code?: number, reason?: string): void;
}

export interface QueueMessage<B = any> {
  id: number;
  name: string;
  body: B;
  createdAt: number;
  /** Answers a sender that used `{wait}`. */
  complete(value?: unknown): void;
}

export interface Log { debug(...a: any[]): void; info(...a: any[]): void; warn(...a: any[]): void; error(...a: any[]): void; log(...a: any[]): void }

export interface ActorContext<S = any, V = any, CS = any> {
  readonly name: string;
  readonly key: string[];
  readonly env: any;
  readonly log: Log;
  /** Persisted (JSON) after every action, hook and timer if it changed. */
  state: S;
  /** Ephemeral: rebuilt on every wake. */
  vars: V;
  /** The raw DO SqlStorage. */
  readonly sql: any;
  db: { execute(sql: string, ...binds: any[]): any[] };
  /** The connection an action was called over (WebSocket only). */
  readonly conn?: Conn<CS>;
  readonly conns: Conn<CS>[];
  broadcast(event: string, ...args: any[]): void;
  schedule: {
    after(ms: number, action: string, ...args: any[]): number;
    at(ts: number | Date, action: string, ...args: any[]): number;
    cancel(id: number): void;
  };
  /** One cron timer per action name: calling again replaces it. */
  cron: {
    every(ms: number, action: string, ...args: any[]): number;
    set(expr: string, action: string, ...args: any[]): number;
    clear(action: string): void;
  };
  queue: {
    next(name: string): QueueMessage | undefined;
    next(name: string, opts: { count: number }): QueueMessage[];
  };
  waitUntil(p: Promise<any>): void;
  destroy(): Promise<void>;
}

export type Action<C> = (c: C, ...args: any[]) => any;

export interface ActorDefinition<S = any, V = any, CS = any> {
  state?: S;
  createState?(c: ActorContext<S, V, CS>, input?: any): S | Promise<S>;
  vars?: V;
  createVars?(c: ActorContext<S, V, CS>): V | Promise<V>;
  connState?: CS;
  createConnState?(c: ActorContext<S, V, CS>, params: any): CS | Promise<CS>;
  actions?: Record<string, Action<ActorContext<S, V, CS>>>;
  onMigrate?(c: ActorContext<S, V, CS>): void | Promise<void>;
  onCreate?(c: ActorContext<S, V, CS>, input?: any): void | Promise<void>;
  onWake?(c: ActorContext<S, V, CS>): void | Promise<void>;
  onSleep?(c: ActorContext<S, V, CS>): void | Promise<void>;
  onDestroy?(c: ActorContext<S, V, CS>): void | Promise<void>;
  /** Throw to refuse the connection. */
  onBeforeConnect?(c: ActorContext<S, V, CS>, params: any): void | Promise<void>;
  onConnect?(c: ActorContext<S, V, CS>, conn: Conn<CS>): void | Promise<void>;
  onDisconnect?(c: ActorContext<S, V, CS>, conn: Conn<CS>): void | Promise<void>;
  onQueue?(c: ActorContext<S, V, CS>, name: string): void | Promise<void>;
  onRequest?(c: ActorContext<S, V, CS>, request: Request): Response | Promise<Response>;
}

export interface Actor<D = ActorDefinition> { __wkActor: true; def: D }

export function actor<S, V, CS, const D extends ActorDefinition<S, V, CS>>(def: D & ActorDefinition<S, V, CS>): Actor<D>;

export interface Setup<Use> {
  /** Export this as the Durable Object class. */
  Actor: new (ctx: any, env: any) => any;
  use: Use;
  fetch(request: Request, env: any, ctx?: any): Promise<Response> | Response;
}

export function setup<Use extends Record<string, Actor>>(opts: {
  use: Use;
  binding?: string;
  fetch?: (request: Request, env: any, ctx?: any) => Response | Promise<Response>;
}): Setup<Use>;

/** Next matching minute (UTC) strictly after `from`, for a 5-field cron expression. */
export function nextCron(expr: string, from?: number): number;
export function parseCron(expr: string): unknown;
/** null if the SQL is allowed in the inspector, else the reason it is refused. */
/** `{error}` when refused, else `{sql}`: the statement to run (a SELECT/WITH wrapped as a subquery). */
export function readOnlySql(sql: string): { error: string; sql?: undefined } | { sql: string; error?: undefined };
