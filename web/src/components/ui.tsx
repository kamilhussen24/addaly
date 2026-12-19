import { AnchorHTMLAttributes, ButtonHTMLAttributes, ReactNode, useEffect, useRef, useState } from 'react';
import { MessageSquare } from 'lucide-react';
import { navigate } from '../lib/router';

export function Link({ href, onClick, ...rest }: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
  return (
    <a
      href={href}
      {...rest}
      onClick={(e) => {
        onClick?.(e);
        if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        if (rest.target === '_blank' || /^(https?:|mailto:)/.test(href)) return;
        e.preventDefault();
        navigate(href);
      }}
    />
  );
}

type Variant = 'primary' | 'soft' | 'ghost' | 'danger';
type Size = 'sm' | 'md' | 'lg';
const sizes: Record<Size, string> = { sm: 'h-10 px-4 text-sm', md: 'h-12 px-5 text-[15px]', lg: 'h-[52px] px-7 text-base' };

interface BtnBase {
  variant?: Variant;
  size?: Size;
  className?: string;
  children: ReactNode;
}

export function Btn({ variant = 'primary', size = 'md', className = '', children, ...rest }: BtnBase & ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button data-ripple {...rest} className={`btn-${variant} ${sizes[size]} ${className} disabled:pointer-events-none disabled:opacity-50`}>
      {children}
    </button>
  );
}

export function LinkBtn({ variant = 'primary', size = 'md', className = '', children, ...rest }: BtnBase & AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
  return (
    <Link data-ripple {...rest} className={`btn-${variant} ${sizes[size]} ${className}`}>
      {children}
    </Link>
  );
}

export function Logo({ size = '1em', className = '' }: { size?: number | string; className?: string }) {
  return (
    <span className={`inline-flex items-center gap-2.5 font-bold leading-none ${className}`}>
      <MessageSquare size={size} strokeWidth={2} className="text-accent" aria-hidden />
      <span>Addaly</span>
    </span>
  );
}

export function Reveal({ children, delay = 0, className = '' }: { children: ReactNode; delay?: number; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [shown, setShown] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (!('IntersectionObserver' in window)) return setShown(true);
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setShown(true);
          io.disconnect();
        }
      },
      { rootMargin: '0px 0px -8% 0px', threshold: 0.1 },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);
  return (
    <div ref={ref} className={`reveal ${shown ? 'in' : ''} ${className}`} style={{ ['--d' as string]: `${delay}ms` }}>
      {children}
    </div>
  );
}

// Bottom sheet with an enter and an exit animation.
export function Sheet({ open, onClose, children, label }: { open: boolean; onClose: () => void; children: ReactNode; label: string }) {
  const [mounted, setMounted] = useState(open);
  const [closing, setClosing] = useState(false);
  useEffect(() => {
    if (open) {
      setMounted(true);
      setClosing(false);
    } else if (mounted) {
      setClosing(true);
      const t = window.setTimeout(() => {
        setMounted(false);
        setClosing(false);
      }, 230);
      return () => window.clearTimeout(t);
    }
  }, [open, mounted]);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);
  if (!mounted) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center sm:items-center" role="dialog" aria-modal="true" aria-label={label}>
      <div className={`absolute inset-0 bg-black/55 ${closing ? 'anim-scrim-out' : 'anim-scrim-in'}`} onClick={onClose} />
      <div className={`relative w-full max-w-md rounded-t-[28px] border border-line bg-surface px-5 pt-5 shadow-2xl sm:rounded-[28px] ${closing ? 'anim-sheet-out' : 'anim-sheet-in'}`} style={{ paddingBottom: 'calc(max(1rem, env(safe-area-inset-bottom)) + 0.75rem)' }}>
        {children}
      </div>
    </div>
  );
}

export function Toast({ text }: { text: string | null }) {
  if (!text) return null;
  return (
    <div role="status" className="anim-toast pointer-events-none fixed left-1/2 top-[76px] z-50 w-[calc(100%-32px)] max-w-sm -translate-x-1/2 rounded-2xl border border-line bg-surface px-4 py-3 text-center text-sm font-medium shadow-xl">
      {text}
    </div>
  );
}

export function Skeleton({ className = '' }: { className?: string }) {
  return <div className={`anim-shimmer rounded-xl bg-surface2 ${className}`} />;
}

export function Count({ n }: { n: number }) {
  const [shown, setShown] = useState(n);
  const [out, setOut] = useState<{ v: number; up: boolean } | null>(null);
  useEffect(() => {
    if (n === shown) return;
    setOut({ v: shown, up: n > shown });
    setShown(n);
    const t = window.setTimeout(() => setOut(null), 360);
    return () => window.clearTimeout(t);
  }, [n]); // eslint-disable-line react-hooks/exhaustive-deps
  const up = out ? out.up : true;
  return (
    <span className="inline-grid overflow-hidden align-bottom tabular-nums" aria-label={n.toLocaleString()}>
      <span key={shown} className={out ? (up ? 'count-in-up' : 'count-in-down') : ''} style={{ gridArea: '1 / 1' }}>{shown.toLocaleString()}</span>
      {out && <span key={'o' + out.v} aria-hidden className={up ? 'count-out-up' : 'count-out-down'} style={{ gridArea: '1 / 1' }}>{out.v.toLocaleString()}</span>}
    </span>
  );
}
