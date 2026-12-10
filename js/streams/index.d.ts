export interface StreamOptions {
  contentType?: string;
  ttl?: number;
  longPollMs?: number;
  sseMs?: number;
  pageSize?: number;
}
export interface StreamRecord<T = unknown> { offset: string; data: T; at: number }
export interface ReadResult<T = unknown> { records: StreamRecord<T>[]; nextOffset: string; upToDate: boolean; closed: boolean }
export interface AppendOptions {
  seq?: string;
  close?: boolean;
  producer?: { id: string; epoch: number; seq: number };
}
/** An actor definition: pass it to `setup({ use: { name: stream() } })`. */
export function stream(opts?: StreamOptions): {
  actions: {
    create(c: unknown, o?: { contentType?: string; ttl?: number }): boolean;
    append(c: unknown, data: unknown, o?: AppendOptions): { nextOffset: string; duplicate: boolean };
    read(c: unknown, from?: string, limit?: number): ReadResult;
    info(c: unknown): { contentType: string; ttl: number | null; closed: boolean; nextOffset: string; createdAt: number };
  };
  onMigrate(c: unknown): void;
  onCreate(c: unknown, input?: { contentType?: string; ttl?: number }): void;
  onRequest(c: unknown, request: Request): Promise<Response>;
};
export class StreamError extends Error { status: number; code: string; headers: Record<string, string> }
export function streamCore(sql: { exec(sql: string, ...binds: unknown[]): { toArray(): any[] } }, o?: { now?: () => number }): any;
export function pad(n: number): string;
