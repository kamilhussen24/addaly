interface TurnstileApi {
  render: (el: HTMLElement, opts: Record<string, unknown>) => string;
  remove: (id: string) => void;
}
declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

let loader: Promise<void> | null = null;

function load(): Promise<void> {
  if (window.turnstile) return Promise.resolve();
  if (!loader) {
    loader = new Promise((resolve, reject) => {
      const s = document.createElement('script');
      s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
      s.async = true;
      s.onload = () => resolve();
      s.onerror = () => {
        loader = null;
        reject(new Error('Could not load the security check'));
      };
      document.head.appendChild(s);
    });
  }
  return loader;
}

// The card around the widget is shown only while Cloudflare needs a tap.
type Listener = (visible: boolean) => void;
let listener: Listener | null = null;
export function onCheckVisible(fn: Listener | null) {
  listener = fn;
}

// Resolves with a one time token. The widget only becomes visible if Cloudflare needs interaction.
export async function getTurnstileToken(siteKey: string, container: HTMLElement, theme: 'dark' | 'light'): Promise<string> {
  await load();
  return new Promise((resolve, reject) => {
    const api = window.turnstile;
    if (!api) return reject(new Error('Security check unavailable'));
    let id = '';
    const finish = () => listener?.(false);
    const timer = window.setTimeout(() => {
      if (id) api.remove(id);
      finish();
      reject(new Error('Security check timed out'));
    }, 45000);
    id = api.render(container, {
      sitekey: siteKey,
      action: 'chat',
      theme,
      appearance: 'interaction-only',
      'before-interactive-callback': () => listener?.(true),
      'after-interactive-callback': finish,
      callback: (token: string) => {
        window.clearTimeout(timer);
        finish();
        window.setTimeout(() => api.remove(id), 50);
        resolve(token);
      },
      'error-callback': () => {
        window.clearTimeout(timer);
        finish();
        reject(new Error('Security check failed'));
      },
    });
  });
}

// The check is started early, while the visitor is still on the age screen, so that pressing the
// search button does not wait for it. A token lives five minutes, so an old one is thrown away.
let early: { p: Promise<string>; at: number } | null = null;

export function prefetchTurnstile(siteKey: string, container: HTMLElement, theme: 'dark' | 'light') {
  if (early && Date.now() - early.at < 200000) return;
  const p = getTurnstileToken(siteKey, container, theme);
  p.catch(() => { early = null; });
  early = { p, at: Date.now() };
}

export async function takeTurnstileToken(siteKey: string, container: HTMLElement, theme: 'dark' | 'light'): Promise<string> {
  const e = early;
  early = null;
  if (e && Date.now() - e.at < 240000) {
    try {
      return await e.p;
    } catch {
      /* fall through to a fresh check */
    }
  }
  return getTurnstileToken(siteKey, container, theme);
}
