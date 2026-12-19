export interface PublicConfig {
  turnstileSiteKey: string;
  contactEmail: string;
  passed?: boolean;
}

export async function getConfig(): Promise<PublicConfig> {
  try {
    const r = await fetch('/api/config');
    if (r.ok) return await r.json();
  } catch {
    /* offline */
  }
  return { turnstileSiteKey: '', contactEmail: '' };
}

// Sends the Cloudflare token to the server, which answers with a signed pass and sets a cookie.
export async function verifyHuman(tok: string): Promise<string> {
  const r = await fetch('/api/verify', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ tok }),
  });
  if (!r.ok) throw new Error('Check failed');
  const j = await r.json();
  if (typeof j.pass !== 'string') throw new Error('Check failed');
  return j.pass;
}

export async function getOnline(): Promise<number | null> {
  try {
    const r = await fetch('/api/online');
    if (!r.ok) return null;
    const j = await r.json();
    return typeof j.n === 'number' ? j.n : null;
  } catch {
    return null;
  }
}

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export async function adminFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const r = await fetch(path, {
    credentials: 'same-origin',
    ...init,
    headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) },
  });
  let body: unknown = null;
  try {
    body = await r.json();
  } catch {
    /* empty body */
  }
  if (!r.ok) {
    const msg = (body as { error?: string } | null)?.error ?? 'Something went wrong';
    throw new ApiError(r.status, msg);
  }
  return body as T;
}
