import { useEffect, useRef, useState } from 'react';
import { Menu, Moon, Sun, X } from 'lucide-react';
import { Link, Logo } from './ui';
import { useTheme } from '../lib/theme';
import { usePath } from '../lib/router';

export function ThemeButton() {
  const { theme, toggle } = useTheme();
  return (
    <button data-ripple onClick={toggle} aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'} className="icon-btn">
      {theme === 'dark' ? <Moon size={20} /> : <Sun size={20} />}
    </button>
  );
}

const links = [
  { href: '/rules', label: 'Rules' },
  { href: '/privacy', label: 'Privacy' },
  { href: '/terms', label: 'Terms' },
  { href: '/contact', label: 'Contact' },
];

export function Header() {
  const path = usePath();
  // the menu belongs to the page it was opened on, so it is closed in the same render as a page change
  const [openOn, setOpenOn] = useState<string | null>(null);
  const open = openOn === path;
  const setOpen = (v: boolean | ((o: boolean) => boolean)) => setOpenOn((cur) => ((typeof v === 'function' ? v(cur === path) : v) ? path : null));
  const box = useRef<HTMLElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
    document.addEventListener('pointerdown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('pointerdown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [open]);

  return (
    <header ref={box} className="site-header safe-t relative z-20 border-b border-line/70">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-5">
        <Link href="/" aria-label="Addaly home" className="press flex h-11 items-center rounded-xl text-[20px]">
          <Logo />
        </Link>
        <div className="flex items-center gap-1">
          <nav className="mr-3 hidden items-center gap-7 text-[15px] font-medium text-muted md:flex" aria-label="Main">
            {links.map((l) => (
              <Link key={l.href} href={l.href} className={`press leading-none transition-colors hover:text-fg ${path === l.href ? 'text-fg' : ''}`}>
                {l.label}
              </Link>
            ))}
          </nav>
          <ThemeButton />
          <button data-ripple aria-label={open ? 'Close menu' : 'Open menu'} aria-expanded={open} aria-controls="site-menu" onClick={() => setOpen((o) => !o)} className="icon-btn md:hidden">
            <span className="relative h-5 w-5">
              <Menu size={20} className={`absolute inset-0 transition-[opacity,transform] duration-300 ease-soft ${open ? 'rotate-90 opacity-0' : ''}`} />
              <X size={20} className={`absolute inset-0 transition-[opacity,transform] duration-300 ease-soft ${open ? '' : '-rotate-90 opacity-0'}`} />
            </span>
          </button>
        </div>
      </div>
      <div id="site-menu" className="grid transition-[grid-template-rows] duration-300 ease-soft md:hidden" style={{ gridTemplateRows: open ? '1fr' : '0fr' }} aria-hidden={!open}>
        <div className="overflow-hidden">
          <nav className="flex flex-col px-3 pb-3 pt-1" aria-label="Menu">
            {links.map((l, i) => (
              <Link
                key={l.href}
                href={l.href}
                tabIndex={open ? 0 : -1}
                data-ripple
                className={`press relative flex h-12 items-center overflow-hidden rounded-[14px] px-3 text-base font-semibold leading-none transition-[opacity,transform] duration-300 ease-soft hover:bg-surface2 ${path === l.href ? 'text-accent-text' : ''} ${open ? '' : '-translate-y-1 opacity-0'}`}
                style={{ transitionDelay: open ? `${60 + i * 35}ms` : '0ms' }}
              >
                {l.label}
              </Link>
            ))}
          </nav>
        </div>
      </div>
    </header>
  );
}

export function Footer() {
  return (
    <footer className="border-t border-line/70">
      <div className="mx-auto flex max-w-6xl flex-col items-center gap-3 px-5 py-6 text-sm text-muted md:flex-row md:justify-between">
        <span className="order-2 md:order-1">© {new Date().getFullYear()} Addaly. Built by KDex.</span>
        <span className="order-1 flex flex-wrap justify-center gap-x-5 gap-y-2 md:order-2">
          {links.map((l) => (
            <Link key={l.href} href={l.href} className="press transition-colors hover:text-fg">
              {l.label}
            </Link>
          ))}
        </span>
      </div>
    </footer>
  );
}
