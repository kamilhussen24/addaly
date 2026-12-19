import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { ArrowLeft, ArrowUp, Flag, Globe2, MessageSquare, RefreshCw, ShieldAlert, ShieldCheck, SkipForward, WifiOff, X } from 'lucide-react';
import { Btn, Count, Link, Sheet, Toast } from '../components/ui';
import Bubble from '../components/Bubble';
import { EndReason, Msg, REACTIONS, useChat } from '../lib/useChat';
import { useTheme } from '../lib/theme';
import { navigate } from '../lib/router';
import { getConfig, verifyHuman } from '../lib/api';
import { onCheckVisible, takeTurnstileToken } from '../lib/turnstile';

function TypingDots() {
  return (
    <div className="anim-pop flex h-[38px] w-fit items-center gap-1.5 rounded-[18px] rounded-bl-md bg-surface2 px-4" aria-label="Stranger is typing">
      {[0, 1, 2].map((i) => (
        <span key={i} className="anim-dot h-1.5 w-1.5 rounded-full bg-muted" style={{ animationDelay: `${i * 160}ms` }} />
      ))}
    </div>
  );
}

const ENDED: Record<EndReason, { title: string; text: string }> = {
  stranger: { title: 'Stranger left', text: 'They ended the chat or moved on. Nothing was saved.' },
  self: { title: 'You left the chat', text: 'The conversation is gone. Nothing was saved.' },
  reported: { title: 'Chat reported', text: 'Thanks for letting us know. The conversation is gone.' },
  check: { title: 'Check failed', text: 'We could not confirm you are a person. Please try again.' },
};

// first press arms the button for a moment, the second press does the action
function useTwoTap(needed: boolean, action: () => void) {
  const [armed, setArmed] = useState(false);
  const timer = useRef<number>();
  useEffect(() => () => window.clearTimeout(timer.current), []);
  useEffect(() => {
    if (!needed) setArmed(false);
  }, [needed]);
  const press = () => {
    if (!needed) return action();
    if (armed) {
      window.clearTimeout(timer.current);
      setArmed(false);
      return action();
    }
    setArmed(true);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setArmed(false), 3000);
  };
  return { armed, press };
}

function Center({ icon, title, text, children, big }: { icon: React.ReactNode; title: string; text: string; children?: React.ReactNode; big?: boolean }) {
  return (
    <div className="anim-rise m-auto flex w-full max-w-sm flex-col items-center px-6 text-center">
      {big ? (
        <div className="orb mb-6" aria-hidden="true">
          <span className="orb-arc" />
          <span className="orb-disc"><MessageSquare size={28} /></span>
        </div>
      ) : (
        <div className="mb-5 flex h-16 w-16 items-center justify-center rounded-[20px] border border-line bg-surface text-accent">{icon}</div>
      )}
      <h2 className="text-xl font-bold">{title}</h2>
      <p className="mt-2 text-[15px] leading-relaxed text-muted">{text}</p>
      {children && <div className="mt-6 flex w-full flex-col gap-3">{children}</div>}
    </div>
  );
}

const AGE_KEY = 'addaly-age';
function ageOk(): boolean {
  try { return localStorage.getItem(AGE_KEY) === '1'; } catch { return false; }
}

function AgeGate({ onAccept }: { onAccept: () => void }) {
  return (
    <div className="flex min-h-[100dvh] items-center justify-center px-5 py-8">
      <div className="anim-rise w-full max-w-sm text-center">
        <div className="mx-auto flex h-16 w-16 items-center justify-center rounded-2xl border border-line bg-surface text-accent">
          <ShieldCheck size={28} />
        </div>
        <h1 className="mt-6 text-2xl font-bold tracking-tight">Before you start</h1>
        <p className="mt-2 text-[15px] leading-relaxed text-muted">
          Addaly is for people aged 18 or older. By continuing you agree to the <Link href="/rules" className="font-semibold text-accent-text underline-offset-2 hover:underline">Rules</Link> and <Link href="/terms" className="font-semibold text-accent-text underline-offset-2 hover:underline">Terms</Link>.
        </p>
        <div className="mt-6 grid gap-3">
          <Btn size="lg" className="w-full" onClick={onAccept}>I am 18 or older</Btn>
          <Btn variant="ghost" size="lg" className="w-full" onClick={() => navigate('/')}>Back to home</Btn>
        </div>
      </div>
    </div>
  );
}

type CheckState = 'working' | 'tap' | 'failed';

// The human check page. It sits in front of the chat, so the chat only opens once the visitor has passed.
// It stays mounted and hidden while the visitor is still on the age screen, so the check can run behind it.
function CheckPage({ show, state, boxRef, onRetry }: { show: boolean; state: CheckState; boxRef: React.RefObject<HTMLDivElement>; onRetry: () => void }) {
  const failed = state === 'failed';
  return (
    <div
      aria-hidden={!show}
      className={`fixed inset-0 z-[70] flex items-center justify-center bg-ground px-6 transition-[opacity,visibility] duration-200 ${show ? 'visible opacity-100' : 'invisible pointer-events-none opacity-0'}`}
    >
      <div className="w-full max-w-sm text-center">
        {failed ? (
          <div className="mx-auto mb-6 flex h-16 w-16 items-center justify-center rounded-[20px] border border-line bg-surface text-accent"><ShieldAlert size={28} /></div>
        ) : (
          <div className="orb mx-auto mb-6" aria-hidden="true">
            <span className="orb-arc" />
            <span className="orb-disc"><ShieldCheck size={30} /></span>
          </div>
        )}
        <h1 className="text-xl font-bold">{failed ? 'The check took too long' : 'Checking your browser'}</h1>
        <p className="mt-2 text-[15px] leading-relaxed text-muted">
          {failed ? 'Your connection may be slow. Try again.' : state === 'tap' ? 'Tap the box to continue.' : 'This takes a second. You will be in the chat right after.'}
        </p>
        <div ref={boxRef} className={`flex justify-center ${failed ? 'hidden' : state === 'tap' ? 'mt-5 min-h-[65px]' : ''}`} />
        {failed && (
          <div className="mt-6 grid gap-3">
            <Btn size="lg" onClick={onRetry}>Try again</Btn>
            <Btn variant="ghost" onClick={() => navigate('/')}>Back to home</Btn>
          </div>
        )}
      </div>
    </div>
  );
}

export default function Chat() {
  const { theme } = useTheme();
  const [siteKey, setSiteKey] = useState<string | null>(null);
  const [passed, setPassed] = useState(false);
  const [state, setState] = useState<CheckState>('working');
  const [adult, setAdult] = useState(ageOk);
  const box = useRef<HTMLDivElement>(null);
  const running = useRef(false);

  const runCheck = useCallback(async (key: string) => {
    if (running.current || !box.current) return;
    running.current = true;
    setState('working');
    try {
      const tok = await takeTurnstileToken(key, box.current, theme);
      await verifyHuman(tok);
      setPassed(true);
    } catch {
      setState('failed');
    } finally {
      running.current = false;
    }
  }, [theme]);

  useEffect(() => {
    onCheckVisible((v) => setState((s) => (s === 'failed' ? s : v ? 'tap' : 'working')));
    getConfig().then((c) => {
      setPassed(!!c.passed);
      setSiteKey(c.turnstileSiteKey || '');
      if (c.turnstileSiteKey && !c.passed) void runCheck(c.turnstileSiteKey);
    });
    return () => onCheckVisible(null);
  }, []);

  const needCheck = !!siteKey && !passed;
  let body: React.ReactNode;
  if (!adult) {
    body = <AgeGate onAccept={() => { try { localStorage.setItem(AGE_KEY, '1'); } catch { /* ignore */ } setAdult(true); }} />;
  } else if (siteKey === null || needCheck) {
    body = <div className="h-[100dvh]" />;
  } else {
    body = <ChatInner siteKey={siteKey} passed={passed || !siteKey} theme={theme} box={box} />;
  }
  return (
    <>
      {body}
      <CheckPage show={needCheck && (adult || state === 'tap')} state={state} boxRef={box} onRetry={() => siteKey && runCheck(siteKey)} />
    </>
  );
}

function ChatInner({ siteKey, passed, theme, box }: { siteKey: string; passed: boolean; theme: 'dark' | 'light'; box: React.RefObject<HTMLDivElement> }) {
  const c = useChat({ siteKey, passed, theme, challengeBox: box });
  const [text, setText] = useState('');
  const [reportOpen, setReportOpen] = useState(false);
  const list = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const stick = useRef(true);
  const [reply, setReply] = useState<Msg | null>(null);
  const [picker, setPicker] = useState<{ msg: Msg; rect: DOMRect } | null>(null);
  const [flash, setFlash] = useState<number | null>(null);

  useEffect(() => {
    document.documentElement.classList.add('chat-lock');
    return () => document.documentElement.classList.remove('chat-lock');
  }, []);

  useEffect(() => {
    if (c.phase !== 'chatting') {
      setReply(null);
      setPicker(null);
    }
  }, [c.phase]);

  const startReply = useCallback((m: Msg) => {
    setPicker(null);
    setReply(m);
    input.current?.focus();
  }, []);
  const openPicker = useCallback((m: Msg, rect: DOMRect) => {
    setPicker({ msg: m, rect });
  }, []);
  const jump = useCallback((id: number) => {
    const el = list.current?.querySelector<HTMLElement>(`[data-mid="${id}"]`);
    if (!el) return;
    stick.current = false;
    el.scrollIntoView({ block: 'center', behavior: 'smooth' });
    setFlash(id);
    window.setTimeout(() => setFlash((f) => (f === id ? null : f)), 1200);
  }, []);

  useLayoutEffect(() => {
    const el = list.current;
    if (el && stick.current) el.scrollTo({ top: el.scrollHeight, behavior: 'smooth' });
  }, [c.msgs, c.typing]);

  const grow = () => {
    const el = input.current;
    if (!el) return;
    el.style.height = '0px';
    el.style.height = `${Math.min(el.scrollHeight, 120)}px`;
  };

  const submit = () => {
    if (c.send(text, reply)) {
      setText('');
      setReply(null);
      stick.current = true;
      requestAnimationFrame(grow);
    }
  };

  const chatting = c.phase === 'chatting';
  const away = c.reconnecting || c.peerAway;
  const hasTalked = chatting && c.msgs.length > 0;
  let lastMine = -1;
  for (let i = c.msgs.length - 1; i >= 0; i--) {
    if (c.msgs[i].mine) {
      lastMine = i;
      break;
    }
  }
  const back = useTwoTap(hasTalked, () => {
    c.leave();
    navigate('/');
  });
  const skip = useTwoTap(hasTalked, c.next);

  return (
    <div className="fixed inset-0 flex justify-center bg-ground">
    <div className="flex h-full w-full max-w-3xl flex-col bg-ground sm:border-x sm:border-line/60">
      <header className="flex shrink-0 items-center gap-2 border-b border-line/70 px-2 pb-2.5 min-[360px]:gap-3" style={{ paddingTop: 'max(env(safe-area-inset-top), 0.625rem)' }}>
        <button data-ripple onClick={back.press} aria-label={back.armed ? 'Tap again to leave' : 'Leave chat'} className={`icon-btn transition-colors duration-200 ${back.armed ? '!bg-danger/15 !text-danger' : ''}`}>
          <ArrowLeft size={22} />
        </button>
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <div className={`hidden h-10 w-10 shrink-0 items-center justify-center rounded-full min-[360px]:flex bg-accent-soft text-accent-text transition-opacity ${chatting ? '' : 'opacity-60'}`}>
            <MessageSquare size={18} />
          </div>
          <div className="min-w-0 leading-tight">
            <div className="truncate text-[15px] font-semibold">{chatting ? 'Stranger' : c.phase === 'searching' ? 'Searching' : 'Addaly'}</div>
            <div className="flex items-center gap-1.5 text-xs text-muted">
              <span className={`h-1.5 w-1.5 rounded-full ${chatting ? (away ? 'bg-muted/60' : 'bg-online') : c.phase === 'searching' && c.online !== null && !c.reconnecting ? 'live-dot bg-online' : 'bg-muted/60'}`} />
              <span className="truncate">{chatting ? (c.reconnecting ? 'Reconnecting' : c.peerAway ? 'Away' : c.typing ? 'typing' : 'Online') : c.phase === 'blocked' ? 'Not available' : c.online !== null ? <><Count n={c.online} /> online</> : 'Connecting'}</span>
            </div>
          </div>
        </div>
        <Btn variant="soft" size="sm" onClick={skip.press} disabled={c.phase === 'connecting' || c.phase === 'searching' || c.phase === 'offline' || c.phase === 'banned' || c.phase === 'blocked'} className={`gap-1.5 !px-4 transition-colors duration-200 ${skip.armed ? '!bg-danger/15 !text-danger' : ''}`}>
          <SkipForward size={16} />
          <span className="grid">
            <span className={`col-start-1 row-start-1 transition-opacity duration-200 ${skip.armed ? 'opacity-0' : ''}`}>Next</span>
            <span aria-hidden={!skip.armed} className={`col-start-1 row-start-1 transition-opacity duration-200 ${skip.armed ? '' : 'opacity-0'}`}>Sure?</span>
          </span>
        </Btn>
        <button data-ripple onClick={() => setReportOpen(true)} disabled={!chatting} aria-label="Report" className="icon-btn text-muted disabled:opacity-40">
          <Flag size={22} />
        </button>
      </header>

      <main className="relative flex min-h-0 flex-1 flex-col">
        <div
          ref={list}
          onScroll={(e) => {
            const el = e.currentTarget;
            stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
          }}
          className={`${chatting ? "chat-bg " : ""}flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto overscroll-contain px-4 py-4`}
        >
          {c.phase === 'connecting' && <Center icon={<RefreshCw size={26} className="animate-spin" />} title="Connecting" text="Just a moment." />}
          {c.phase === 'offline' && (
            <Center icon={<WifiOff size={26} />} title="Connection lost" text="Check your internet and try again.">
              <Btn onClick={c.startNew}>Reconnect</Btn>
            </Center>
          )}
          {c.phase === 'blocked' && (
            <Center icon={<Globe2 size={26} />} title="Bangladesh only" text="Addaly is open in Bangladesh for now.">
              <Btn variant="ghost" onClick={() => navigate('/')}>Back to home</Btn>
            </Center>
          )}
          {c.phase === 'banned' && (
            <Center icon={<ShieldAlert size={26} />} title="Chat paused" text="Too many reports were made about this connection. Please try again in a few minutes.">
              <Btn variant="ghost" onClick={() => navigate('/rules')}>Read the rules</Btn>
            </Center>
          )}
          {c.phase === 'searching' && (
            <Center
              big
              icon={null}
              title="Looking for someone"
              text="Hold on, we are finding a stranger for you."
            />
          )}
          {c.phase === 'ended' && (
            <Center icon={<MessageSquare size={26} />} title={ENDED[c.reason].title} text={ENDED[c.reason].text}>
              <Btn size="lg" onClick={c.startNew}>Start a new chat</Btn>
              <Btn variant="ghost" onClick={() => navigate('/')}>Back to home</Btn>
            </Center>
          )}

          {chatting &&
            c.msgs.map((m, i) => <Bubble key={m.id} msg={m} status={m.mine && !m.failed && i === lastMine ? (c.seenId >= m.id ? 'seen' : 'sent') : undefined} flash={flash === m.id} onReply={startReply} onPick={openPicker} onJump={jump} />)}
          {chatting && c.msgs.length === 0 && !c.typing && (
            <p className="anim-fade m-auto text-center text-sm text-muted">You are connected. Say hello.</p>
          )}
          {chatting && c.typing && <TypingDots />}
        </div>

        <div className="shrink-0 px-3 pb-3 pt-1" style={{ paddingBottom: 'max(0.75rem, env(safe-area-inset-bottom))' }}>
          {reply && (
            <div className="anim-pop mb-2 flex items-center gap-3 rounded-[18px] border border-line bg-surface py-2 pl-3 pr-1.5">
              <span className="self-stretch w-[3px] shrink-0 rounded-full bg-accent" />
              <div className="min-w-0 flex-1 leading-snug">
                <div className="text-xs font-semibold text-accent-text">Replying to {reply.mine ? 'yourself' : 'Stranger'}</div>
                <div className="truncate text-sm text-muted">{reply.text}</div>
              </div>
              <button type="button" onPointerDown={(e) => e.preventDefault()} onMouseDown={(e) => e.preventDefault()} onClick={() => setReply(null)} aria-label="Cancel reply" className="icon-btn !h-9 !w-9 text-muted">
                <X size={18} />
              </button>
            </div>
          )}
          <form
            onSubmit={(e) => {
              e.preventDefault();
              submit();
            }}
            className={`flex items-end gap-2 rounded-[26px] border border-line bg-surface p-1.5 pl-4 transition-[border-color,opacity] duration-300 focus-within:border-accent/60 ${chatting ? '' : 'opacity-50'}`}
          >
            <textarea
              ref={input}
              rows={1}
              value={text}
              maxLength={1000}
              disabled={!chatting}
              enterKeyHint="send"
              autoComplete="off"
              autoCorrect="on"
              placeholder={chatting ? 'Write a message' : 'Waiting for a stranger'}
              onChange={(e) => {
                setText(e.target.value);
                grow();
                if (e.target.value) c.onInput();
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey && !('ontouchstart' in window)) {
                  e.preventDefault();
                  submit();
                }
              }}
              className="max-h-[120px] min-h-[40px] flex-1 resize-none bg-transparent py-2.5 text-base leading-5 placeholder:text-muted"
            />
            <button
              type="submit"
              data-ripple
              onPointerDown={(e) => e.preventDefault()}
              onMouseDown={(e) => e.preventDefault()}
              disabled={!chatting || !text.trim()}
              aria-label="Send"
              className="press relative flex h-10 w-10 shrink-0 items-center justify-center overflow-hidden rounded-full bg-accent text-accent-ink disabled:bg-surface2 disabled:text-muted"
            >
              <ArrowUp size={20} strokeWidth={2.4} />
            </button>
          </form>
        </div>
      </main>

      {picker && (
        <ReactionBar
          rect={picker.rect}
          current={picker.msg.react}
          onClose={() => setPicker(null)}
          onPick={(k) => {
            c.reactTo(picker.msg, k);
            setPicker(null);
          }}
        />
      )}
      <Toast text={c.notice} />
      <Sheet open={reportOpen} onClose={() => setReportOpen(false)} label="Report this stranger">
        <h3 className="text-lg font-bold">Report this stranger?</h3>
        <p className="mt-2 text-[15px] leading-relaxed text-muted">The chat will end. Reports help us keep Addaly safe.</p>
        <div className="mt-5 grid grid-cols-2 gap-3">
          <Btn variant="ghost" onClick={() => setReportOpen(false)}>Cancel</Btn>
          <Btn
            variant="danger"
            onClick={() => {
              setReportOpen(false);
              c.report();
            }}
          >
            Report
          </Btn>
        </div>
      </Sheet>
    </div>
    </div>
  );
}

function ReactionBar({ rect, current, onPick, onClose }: { rect: DOMRect; current?: string; onPick: (k: string) => void; onClose: () => void }) {
  useEffect(() => {
    const k = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', k);
    return () => window.removeEventListener('keydown', k);
  }, [onClose]);
  const width = REACTIONS.length * 40 + (REACTIONS.length - 1) * 2 + 8;
  const left = Math.max(8, Math.min(window.innerWidth - width - 8, rect.left + rect.width / 2 - width / 2));
  const above = rect.top > 72;
  const top = above ? rect.top - 58 : rect.bottom + 8;
  return (
    <div className="fixed inset-0 z-40 select-none" style={{ WebkitTouchCallout: 'none' }} onPointerDown={onClose} onContextMenu={(e) => e.preventDefault()}>
      <div
        role="menu"
        onPointerDown={(e) => e.stopPropagation()}
        className="anim-pop absolute flex items-center gap-0.5 rounded-full border border-line bg-surface p-1 shadow-2xl"
        style={{ left, top, width }}
      >
        {REACTIONS.map((r) => (
          <button
            key={r.key}
            role="menuitem"
            aria-label={r.label}
            onClick={() => onPick(r.key)}
            className={`press flex h-10 w-10 shrink-0 items-center justify-center rounded-full text-[22px] leading-none hover:bg-surface2 ${current === r.key ? 'bg-accent-soft' : ''}`}
          >
            {r.glyph}
          </button>
        ))}
      </div>
    </div>
  );
}
