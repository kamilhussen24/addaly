import { FormEvent, useCallback, useEffect, useRef, useState } from 'react';
import { Activity, BarChart3, Cpu, Flag, LogOut, MemoryStick, MessageSquare, Plus, ShieldBan, ShieldCheck, Users, X, Lock, Globe2, MapPin } from 'lucide-react';
import { ThemeButton } from '../../components/chrome';
import { Btn, Logo, Skeleton, Toast } from '../../components/ui';
import { ApiError, adminFetch } from '../../lib/api';
import { navigate, usePath } from '../../lib/router';

interface Stats {
  online: number; chats: number; peak: number; blocked: number; reports: number;
  hourly: number[]; cpu: number; mem: number; appMemMB: number; maxConns: number; uptime: number; version: string;
}
interface Settings { words: string[]; links: string[]; blockAllLinks: boolean; maskWords: boolean; autoBan: boolean; region: 'all' | 'BD'; blockPhones: boolean; blockEmails: boolean; humanCheck: boolean; turnstileReady?: boolean }

function Login({ onDone }: { onDone: () => void }) {
  const [pw, setPw] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setErr('');
    try {
      await adminFetch('/api/admin/login', { method: 'POST', body: JSON.stringify({ password: pw }) });
      onDone();
    } catch (x) {
      setErr(x instanceof ApiError ? x.message : 'Could not sign in');
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="flex min-h-[100dvh] items-center justify-center px-5">
      <form onSubmit={submit} className="anim-rise card w-full max-w-sm p-7">
        <Logo className="text-xl" />
        <h1 className="mt-6 text-2xl font-bold">Admin sign in</h1>
        <label className="mt-5 block text-sm font-medium text-muted" htmlFor="pw">Password</label>
        <div className="mt-2 flex h-12 items-center gap-3 rounded-[14px] border border-line bg-ground px-4 transition-colors focus-within:border-accent/60">
          <Lock size={18} className="text-muted" />
          <input id="pw" type="password" autoComplete="current-password" value={pw} onChange={(e) => setPw(e.target.value)} className="min-w-0 flex-1 bg-transparent text-base" />
        </div>
        {err && <p className="anim-fade mt-3 text-sm text-danger">{err}</p>}
        <Btn type="submit" className="mt-6 w-full" disabled={busy || !pw}>Sign in</Btn>
      </form>
    </div>
  );
}

function compact(n: number): string {
  const a = Math.abs(n);
  const fmt = (v: number, u: string) => `${(Math.round(v * 10) / 10).toString().replace(/\.0$/, '')}${u}`;
  if (a >= 1e9) return fmt(n / 1e9, 'B');
  if (a >= 1e6) return fmt(n / 1e6, 'M');
  if (a >= 1e3) return fmt(n / 1e3, 'K');
  return String(n);
}

function StatCard({ icon: Icon, label, value }: { icon: typeof Users; label: string; value: number | null }) {
  const [full, setFull] = useState(false);
  const big = value !== null && Math.abs(value) >= 1000;
  return (
    <button type="button" data-ripple onClick={() => big && setFull((f) => !f)} aria-label={value === null ? label : `${label} ${value.toLocaleString()}`} className="card press relative w-full min-w-0 overflow-hidden p-4 text-left sm:p-5">
      <div className="flex items-start gap-2 text-sm leading-5 text-muted"><Icon size={16} className="mt-[2px] shrink-0" /><span className="min-w-0">{label}</span></div>
      <div className="mt-2 h-9 overflow-hidden whitespace-nowrap font-extrabold leading-9 tracking-tight">
        {value === null ? <Skeleton className="h-9 w-20" /> : full ? <span className="anim-fade text-2xl">{value.toLocaleString()}</span> : <span className="anim-fade text-3xl">{compact(value)}</span>}
      </div>
    </button>
  );
}

function Meter({ icon: Icon, label, pct, note }: { icon: typeof Cpu; label: string; pct: number | null; note: string }) {
  const p = Math.max(0, Math.min(100, pct ?? 0));
  return (
    <div className="card p-4 sm:p-5">
      <div className="flex items-center justify-between text-sm">
        <span className="flex items-center gap-2 text-muted"><Icon size={16} />{label}</span>
        <span className="font-semibold">{pct === null ? '' : `${Math.round(p)}%`}</span>
      </div>
      <div className="mt-3 h-2 overflow-hidden rounded-full bg-surface2">
        <div className="h-full rounded-full bg-accent transition-[width] duration-700 ease-soft" style={{ width: `${p}%` }} />
      </div>
      <div className="mt-2 text-xs text-muted">{note}</div>
    </div>
  );
}

function Dashboard() {
  const [s, setS] = useState<Stats | null>(null);
  const load = useCallback(() => adminFetch<Stats>('/api/admin/stats').then(setS).catch(() => undefined), []);
  useEffect(() => {
    load();
    const id = window.setInterval(load, 5000);
    return () => window.clearInterval(id);
  }, [load]);
  const max = Math.max(1, ...(s?.hourly ?? [1]));
  const up = s ? `${Math.floor(s.uptime / 86400)}d ${Math.floor((s.uptime % 86400) / 3600)}h ${Math.floor((s.uptime % 3600) / 60)}m` : '';
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={Users} label="Online now" value={s ? s.online : null} />
        <StatCard icon={MessageSquare} label="Chats today" value={s ? s.chats : null} />
        <StatCard icon={ShieldBan} label="Blocked today" value={s ? s.blocked : null} />
        <StatCard icon={Flag} label="Reports today" value={s ? s.reports : null} />
      </div>
      <div className="card p-4 sm:p-5">
        <div className="flex items-center justify-between">
          <h2 className="font-bold">Online last 24 hours</h2>
          <span className="text-sm text-muted">{s ? `Peak today ${compact(s.peak)}` : ''}</span>
        </div>
        <div className="mt-5 flex h-40 items-end gap-[3px] sm:gap-1.5" role="img" aria-label="Hourly peak users">
          {(s?.hourly ?? Array.from({ length: 24 }, () => 0)).map((v, i) => (
            <div key={i} className="flex h-full flex-1 items-end">
              <div className="anim-grow w-full rounded-t-md bg-accent/80" style={{ height: `${Math.max(3, (v / max) * 100)}%`, animationDelay: `${i * 18}ms` }} title={`${v}`} />
            </div>
          ))}
        </div>
        <div className="mt-2 flex justify-between text-xs text-muted"><span>24h ago</span><span>Now</span></div>
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <Meter icon={Cpu} label="CPU" pct={s ? s.cpu : null} note={s ? `Uptime ${up}` : ''} />
        <Meter icon={MemoryStick} label="Memory" pct={s ? s.mem : null} note={s ? `App uses ${s.appMemMB.toFixed(0)} MB` : ''} />
        <Meter icon={Activity} label="Connection capacity" pct={s ? (s.online / Math.max(1, s.maxConns)) * 100 : null} note={s ? `${compact(s.online)} of ${compact(s.maxConns)}` : ''} />
      </div>
      {s && <p className="text-center text-xs text-muted">Version {s.version}</p>}
    </div>
  );
}

function Toggle({ on, onChange, label, hint }: { on: boolean; onChange: (v: boolean) => void; label: string; hint: string }) {
  return (
    <button data-ripple role="switch" aria-checked={on} onClick={() => onChange(!on)} className="press relative flex w-full items-center justify-between gap-4 overflow-hidden rounded-[14px] px-1 py-3 text-left">
      <span>
        <span className="block font-semibold leading-snug">{label}</span>
        <span className="mt-0.5 block text-sm leading-snug text-muted">{hint}</span>
      </span>
      <span className={`relative h-7 w-12 shrink-0 rounded-full transition-colors duration-300 ${on ? 'bg-accent' : 'bg-surface2'}`}>
        <span className="absolute left-0.5 top-0.5 h-6 w-6 rounded-full bg-white shadow transition-transform duration-300 ease-soft" style={{ transform: on ? 'translateX(20px)' : 'none' }} />
      </span>
    </button>
  );
}

function ListEditor({ title, hint, placeholder, items, onAdd, onRemove }: { title: string; hint: string; placeholder: string; items: string[]; onAdd: (v: string) => void; onRemove: (v: string) => void }) {
  const [v, setV] = useState('');
  const add = (e: FormEvent) => {
    e.preventDefault();
    const t = v.trim();
    if (t) onAdd(t);
    setV('');
  };
  return (
    <section className="card p-4 sm:p-5">
      <h2 className="font-bold">{title}</h2>
      <p className="mt-1 text-sm text-muted">{hint}</p>
      <form onSubmit={add} className="mt-4 flex gap-2">
        <input value={v} onChange={(e) => setV(e.target.value)} placeholder={placeholder} maxLength={80} autoCapitalize="none" autoCorrect="off" className="h-12 min-w-0 flex-1 rounded-[14px] border border-line bg-ground px-4 text-base transition-colors focus:border-accent/60" />
        <Btn type="submit" className="!px-4" aria-label="Add"><Plus size={20} /></Btn>
      </form>
      <div className="mt-4 flex flex-wrap gap-2">
        {items.length === 0 && <span className="text-sm text-muted">Nothing here yet.</span>}
        {items.map((it) => (
          <span key={it} className="chip anim-pop h-9 pl-4 pr-1">
            {it}
            <button data-ripple onClick={() => onRemove(it)} aria-label={`Remove ${it}`} className="press relative flex h-7 w-7 items-center justify-center overflow-hidden rounded-full text-muted hover:bg-line hover:text-fg"><X size={14} /></button>
          </span>
        ))}
      </div>
    </section>
  );
}

function Blocklist({ toast }: { toast: (t: string) => void }) {
  const [st, setSt] = useState<Settings | null>(null);
  useEffect(() => {
    adminFetch<Settings>('/api/admin/settings').then(setSt).catch(() => undefined);
  }, []);
  const timer = useRef<number>();
  const save = (next: Settings) => {
    setSt(next);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      adminFetch<Settings>('/api/admin/settings', { method: 'PUT', body: JSON.stringify(next) })
        .then((r) => {
          setSt(r);
          toast('Saved');
        })
        .catch(() => toast('Could not save'));
    }, 250);
  };
  if (!st) return <div className="space-y-4"><Skeleton className="h-48" /><Skeleton className="h-48" /></div>;
  const lc = (a: string[]) => Array.from(new Set(a));
  return (
    <div className="space-y-4">
      <section className="card p-4 sm:p-5">
        <h2 className="font-bold">Who can chat</h2>
        <p className="mt-1 text-sm text-muted">Bangladesh blocks visitors from other countries. Everyone can still read the site.</p>
        <div className="mt-4 grid grid-cols-2 gap-2" role="radiogroup" aria-label="Who can chat">
          {([['all', 'Worldwide', Globe2], ['BD', 'Bangladesh', MapPin]] as const).map(([v, label, Icon]) => (
            <button
              key={v}
              data-ripple
              role="radio"
              aria-checked={st.region === v}
              onClick={() => st.region !== v && save({ ...st, region: v })}
              className={`press relative flex h-12 items-center justify-center gap-2 overflow-hidden rounded-[14px] border text-[15px] font-semibold leading-none transition-colors duration-200 ${st.region === v ? 'border-transparent bg-accent text-white' : 'border-line bg-ground text-fg hover:bg-surface2'}`}
            >
              <Icon size={18} />
              {label}
            </button>
          ))}
        </div>
      </section>
      <ListEditor title="Blocked words" hint="Whole word match. Matching words are hidden with stars or the message is blocked." placeholder="Add a word" items={st.words} onAdd={(v) => save({ ...st, words: lc([...st.words, v.toLowerCase()]) })} onRemove={(v) => save({ ...st, words: st.words.filter((x) => x !== v) })} />
      <ListEditor title="Blocked links" hint="Add a domain like t.me, or a pattern like *.xyz to block a whole ending." placeholder="Add a domain" items={st.links} onAdd={(v) => save({ ...st, links: lc([...st.links, v.toLowerCase()]) })} onRemove={(v) => save({ ...st, links: st.links.filter((x) => x !== v) })} />
      <section className="card divide-y divide-line px-4 py-1 sm:px-5">
        <Toggle
          on={st.humanCheck && !!st.turnstileReady}
          onChange={(v) => { if (st.turnstileReady) save({ ...st, humanCheck: v }); }}
          label="Human check"
          hint={st.turnstileReady ? 'Asks new visitors for a quick Cloudflare check before chatting. Turn it on if bots start flooding the site.' : 'The Cloudflare keys are not set on the server, so this cannot be turned on.'}
        />
        <Toggle on={st.blockAllLinks} onChange={(v) => save({ ...st, blockAllLinks: v })} label="Block all links" hint="Any message with a link is not delivered." />
        <Toggle on={st.blockPhones} onChange={(v) => save({ ...st, blockPhones: v })} label="Block phone numbers" hint="A message with a phone number is not delivered." />
        <Toggle on={st.blockEmails} onChange={(v) => save({ ...st, blockEmails: v })} label="Block email addresses" hint="A message with an email address is not delivered." />
        <Toggle on={st.maskWords} onChange={(v) => save({ ...st, maskWords: v })} label="Hide blocked words with stars" hint="Off means a message with a blocked word is not delivered." />
        <Toggle on={st.autoBan} onChange={(v) => save({ ...st, autoBan: v })} label="Auto pause after reports" hint="Pause a user for 15 minutes after reports from 3 different people." />
      </section>
    </div>
  );
}

export default function Admin() {
  const path = usePath();
  const [auth, setAuth] = useState<boolean | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const flash = useCallback((t: string) => {
    setToast(t);
    window.setTimeout(() => setToast(null), 1600);
  }, []);

  useEffect(() => {
    adminFetch('/api/admin/me').then(() => setAuth(true)).catch(() => setAuth(false));
  }, []);

  if (auth === null) return <div className="min-h-[100dvh]" />;
  if (!auth) return <Login onDone={() => setAuth(true)} />;

  const tab = path === '/admin/blocklist' ? 'blocklist' : 'dashboard';
  const tabs = [
    { id: 'dashboard', href: '/admin', label: 'Dashboard', icon: BarChart3 },
    { id: 'blocklist', href: '/admin/blocklist', label: 'Blocklist', icon: ShieldCheck },
  ] as const;
  const logout = async () => {
    await adminFetch('/api/admin/logout', { method: 'POST' }).catch(() => undefined);
    setAuth(false);
    navigate('/admin', { replace: true });
  };

  return (
    <div className="min-h-[100dvh]">
      <div className="min-w-0">
        <header className="safe-t sticky top-0 z-10 border-b border-line bg-ground/85 backdrop-blur-md">
          <div className="mx-auto flex h-16 max-w-5xl items-center justify-between px-5 sm:px-6">
            <h1 className="text-xl font-bold md:hidden">{tab === 'dashboard' ? 'Dashboard' : 'Blocklist'}</h1>
            <Logo className="hidden text-xl md:flex" />
            <nav className="hidden items-center gap-1 md:flex" aria-label="Admin sections">
              {tabs.map((t) => (
                <button key={t.id} data-ripple onClick={() => navigate(t.href)} className={`press relative flex h-10 items-center gap-2 overflow-hidden rounded-[12px] px-4 text-sm font-semibold ${tab === t.id ? 'bg-accent-soft text-accent-text' : 'text-muted hover:bg-surface2 hover:text-fg'}`}>
                  <t.icon size={18} />{t.label}
                </button>
              ))}
            </nav>
            <div className="flex items-center gap-1">
              <ThemeButton />
              <button data-ripple onClick={logout} aria-label="Sign out" className="icon-btn"><LogOut size={20} /></button>
            </div>
          </div>
        </header>
        <main key={tab} className="anim-page mx-auto max-w-5xl px-4 py-6 pb-28 sm:px-6 md:pb-12">
          {tab === 'dashboard' ? <Dashboard /> : <Blocklist toast={flash} />}
        </main>
      </div>

      <nav className="safe-b fixed inset-x-0 bottom-0 z-20 border-t border-line bg-surface/90 backdrop-blur-md md:hidden" aria-label="Admin">
        <div className="grid grid-cols-2 px-2 pt-2 pb-2">
          {tabs.map((t) => (
            <button key={t.id} data-ripple onClick={() => navigate(t.href)} className={`press relative flex h-14 flex-col items-center justify-center gap-1 overflow-hidden rounded-[14px] text-xs font-semibold ${tab === t.id ? 'bg-accent-soft text-accent-text' : 'text-muted'}`}>
              <t.icon size={20} />{t.label}
            </button>
          ))}
        </div>
      </nav>
      <Toast text={toast} />
    </div>
  );
}
