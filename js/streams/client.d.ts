export interface Meta { nextOffset: string; upToDate: boolean; closed: boolean }
export function openStream(url: string, o?: { headers?: Record<string, string> }): {
  create(o?: { contentType?: string; ttl?: number }): Promise<{ created: boolean } & Meta>;
  append(body: unknown, o?: { contentType?: string; seq?: string; close?: boolean; producer?: { id: string; epoch: number; seq: number } }): Promise<Meta & { duplicate: boolean }>;
  read(from?: string, o?: { live?: "long-poll"; cursor?: string; signal?: AbortSignal }): Promise<Meta & { data: unknown[] | Uint8Array | undefined; cursor: string | null }>;
  tail(from: string | undefined, onRecord: (item: unknown, nextOffset: string) => void | Promise<void>): () => void;
  delete(): Promise<void>;
};
