import { useSyncExternalStore } from 'react';
import { flushSync } from 'react-dom';

const listeners = new Set<() => void>();
const notify = () => listeners.forEach((l) => l());

window.addEventListener('popstate', notify);

export function usePath(): string {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => window.location.pathname,
  );
}

type VTDocument = Document & { startViewTransition?: (cb: () => void) => unknown };

export function navigate(to: string, opts: { replace?: boolean } = {}) {
  if (to === window.location.pathname) return;
  const apply = () => {
    if (opts.replace) window.history.replaceState(null, '', to);
    else window.history.pushState(null, '', to);
    window.scrollTo(0, 0);
    notify();
  };
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const doc = document as VTDocument;
  if (doc.startViewTransition && !reduced) {
    doc.startViewTransition(() => flushSync(apply));
  } else {
    apply();
  }
}
