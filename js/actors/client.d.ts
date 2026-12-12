export class ActorError extends Error {
  code: string;
  metadata?: unknown;
  constructor(code: string, message: string, metadata?: unknown);
}

/** The actions of an actor definition, minus the leading context argument, all async. */
export type ActionsOf<A> = A extends { def: { actions: infer X } }
  ? { [K in keyof X as K extends `__${string}` ? never : K]: X[K] extends (c: any, ...args: infer P) => infer R ? (...args: P) => Promise<Awaited<R>> : never }
  : Record<string, (...args: any[]) => Promise<any>>;

export type ActorHandle<A = any> = ActionsOf<A> & {
  readonly name: string;
  readonly key: string[];
  /** Calls an action by name. */
  action(name: string, ...args: any[]): Promise<any>;
  /** Puts a message on the actor's queue; with `wait` (ms) resolves with what the consumer passed to complete(). */
  send(queue: string, body: unknown, opts?: { wait?: number }): Promise<any>;
  connect(params?: unknown): ActorConn<A>;
};

export type ActorConn<A = any> = ActionsOf<A> & {
  /** Subscribes to an event; returns the unsubscribe function. Re-subscribed after a reconnect. */
  on(event: string, cb: (...args: any[]) => void): () => void;
  onOpen(cb: () => void): () => void;
  onClose(cb: () => void): () => void;
  action(name: string, ...args: any[]): Promise<any>;
  close(): void;
};

export interface ActorNamespace<A = any> {
  getOrCreate(key?: string | string[], opts?: { input?: unknown }): ActorHandle<A>;
  /** Errors with actor_not_found on an action or send if the actor was never created. (`.connect()` on it still creates the actor.) */
  get(key?: string | string[]): ActorHandle<A>;
  create(key: string | string[], opts?: { input?: unknown }): ActorHandle<A>;
}

/** `App` is `typeof app.use` from setup(), for typed actions: createClient<typeof app.use>(url). */
export type Client<Use = Record<string, any>> = { [K in keyof Use]: ActorNamespace<Use[K]> } & Record<string, ActorNamespace>;

export function createClient<Use = Record<string, any>>(
  url: string,
  opts?: { fetch?: typeof fetch; WebSocket?: typeof WebSocket | (new (url: string) => any); /** project token for the hosted gateway: Bearer on REST, ?token= on the WebSocket */ token?: string },
): Client<Use>;
