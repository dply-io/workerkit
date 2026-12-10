export class FatalError extends Error {}
export class StepFailedError extends Error { step: string; reason: string }
export class StepTimeoutError extends Error {}
export class HistoryDivergedError extends Error {}
export class RollbackError extends Error {}
export class WorkflowCancelledError extends Error {}

export const Loop: {
  break<T>(value?: T): { __loop: "break"; value: T };
  continue<S>(state?: S): { __loop: "continue"; state: S };
};

export interface StepInfo { name: string; attempt: number; signal: AbortSignal }
export interface StepOptions<T, C = StepInfo> {
  name: string;
  run: (step: C) => T | Promise<T>;
  /** Undo handler, run in reverse order on a terminal workflow failure. */
  rollback?: (step: C, output: T) => unknown;
  /** Retries after the first attempt. Default 3. */
  maxRetries?: number;
  /** ms. Default 100; delay = base * 2^(attempt-1). */
  retryBackoffBase?: number;
  /** ms cap on the delay. Default 30000. */
  retryBackoffMax?: number;
  /** ms, 0 = none. Default 30000. A timeout is fatal unless retryOnTimeout. */
  timeout?: number;
  retryOnTimeout?: boolean;
  /** Result is not stored; the body re-runs on every replay. */
  ephemeral?: boolean;
}
export type TryResult<T> = { ok: true; value: T } | { ok: false; failure: { step: string; error: { message: string } } };
export interface QueueMessage<B = unknown> { id?: string; name: string; body: B; complete(value?: unknown): unknown }
export interface QueueOptions { names?: string[]; count?: number; timeout?: number }
export interface LoopOptions<S, T, C> {
  name: string;
  state?: S;
  run: (ctx: C, state: S) => Promise<T | undefined | { __loop: "continue"; state: S } | { __loop: "break"; value: T }>;
  /** Prune finished iterations every N iterations (default 1). */
  historyEvery?: number;
  /** Iterations kept when pruning (default 1). */
  historyKeep?: number;
}

export interface WorkflowContext<I = unknown> {
  input: I;
  step<T>(name: string, run: (step: StepInfo) => T | Promise<T>): Promise<T>;
  step<T>(opts: StepOptions<T>): Promise<T>;
  tryStep<T>(name: string, run: (step: StepInfo) => T | Promise<T>): Promise<TryResult<T>>;
  tryStep<T>(opts: StepOptions<T>): Promise<TryResult<T>>;
  try<T>(name: string, fn: (ctx: WorkflowContext<I>) => Promise<T>): Promise<TryResult<T>>;
  sleep(name: string, ms: number): Promise<void>;
  sleepUntil(name: string, timestampMs: number): Promise<void>;
  loop<T>(name: string, run: (ctx: WorkflowContext<I>) => Promise<T | undefined | { __loop: "continue" } | { __loop: "break"; value: T }>): Promise<T>;
  loop<S, T>(opts: LoopOptions<S, T, WorkflowContext<I>>): Promise<T>;
  join<B extends Record<string, ((ctx: WorkflowContext<I>) => Promise<any>) | { run: (ctx: WorkflowContext<I>) => Promise<any> }>>(
    name: string, branches: B): Promise<{ [K in keyof B]: B[K] extends (...a: any) => Promise<infer R> ? R : B[K] extends { run: (...a: any) => Promise<infer R> } ? R : never }>;
  race<T>(name: string, branches: { name: string; run: (ctx: WorkflowContext<I>) => Promise<T> }[]): Promise<{ winner: string; value: T }>;
  queue: {
    /** One message, or undefined on timeout; an array if `count` is set. */
    next<B = unknown>(name: string, opts?: QueueOptions): Promise<QueueMessage<B> & any>;
    nextBatch<B = unknown>(name: string, opts?: QueueOptions): Promise<QueueMessage<B>[]>;
  };
  /** 1 for runs that already passed this point under older code, `max` for new runs. */
  getVersion(changeId: string, max: number): Promise<number>;
  /** Retire an entry whose code was deleted, keeping old histories replayable. */
  removed(name: string, type: "step" | "sleep" | "loop" | "join" | "race" | "queue" | "try" | "version" | "checkpoint"): void;
  rollbackCheckpoint(name: string): Promise<void>;
}

export type WorkflowErrorEvent =
  | { type: "step"; step: string; attempt: number; willRetry: boolean; retryDelay: number | null; error: { name: string; message: string } }
  | { type: "rollback"; step: string; error: { name: string; message: string } }
  | { type: "workflow" | "diverged"; error: { name: string; message: string } };

export interface WorkflowOptions {
  /** Defaults for steps: maxRetries, retryBackoffBase, retryBackoffMax, timeout, retryOnTimeout. */
  defaults?: Partial<Pick<StepOptions<unknown>, "maxRetries" | "retryBackoffBase" | "retryBackoffMax" | "timeout" | "retryOnTimeout">>;
  /** Observational; never affects replay. */
  onError?: (c: any, event: WorkflowErrorEvent) => unknown;
  /** Extra actions, state, hooks, events: anything `actor()` accepts. */
  [actorOption: string]: unknown;
  now?: () => number;
}

export type WorkflowStatus = { status: "none" | "running" | "waiting" | "completed" | "failed" | "cancelled" | "blocked"; waits?: unknown[]; error?: { name: string; message: string } };

/** Returns the options object for `actor(...)`: actions start/status/result/cancel/history, plus hooks and a `status` broadcast. */
export function workflow<I = unknown, O = unknown>(fn: (ctx: WorkflowContext<I>, input: I) => Promise<O>, opts?: WorkflowOptions): Record<string, unknown>;

export interface Host {
  load(): Promise<any | null>;
  save(history: any): Promise<void>;
  setTimer(id: string, atMs: number): void | Promise<void>;
  clearTimer(id: string): void | Promise<void>;
  takeQueue(name: string, count: number): Promise<{ id?: string; body: unknown }[]>;
  now(): number;
  completeQueue?(id: string | undefined, name: string, value: unknown): unknown;
}
export type RunOutcome =
  | { status: "completed"; value: any } | { status: "failed"; error: { name: string; message: string } }
  | { status: "cancelled" } | { status: "suspended"; waits: ({ timer: number; id: string } | { queue: string[] })[] };
export function createEngine(host: Host, fn: (ctx: WorkflowContext<any>, input: any) => Promise<any>, opts?: { defaults?: WorkflowOptions["defaults"]; onError?: (e: WorkflowErrorEvent) => unknown; stepContext?: (info: StepInfo) => any }):
  { run(input?: unknown): Promise<RunOutcome>; cancel(): Promise<string | null> };
