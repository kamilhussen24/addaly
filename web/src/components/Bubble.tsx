import { memo, useRef } from 'react';
import { Check, CheckCheck, CornerUpLeft, SmilePlus } from 'lucide-react';
import { Msg, REACTIONS } from '../lib/useChat';

interface Props {
  msg: Msg;
  flash: boolean;
  onReply: (m: Msg) => void;
  onPick: (m: Msg, rect: DOMRect) => void;
  onJump: (id: number) => void;
  status?: 'sent' | 'seen';
}

const ARM = 64; // finger travel in px that arms the reply
const LONG = 450;

function soft(dx: number) {
  // soft spring like resistance, the bubble never travels more than 80px
  return 80 * (1 - Math.exp(-dx / 80));
}

function Bubble({ msg, flash, onReply, onPick, onJump, status }: Props) {
  const row = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const hint = useRef<HTMLDivElement>(null);
  const st = useRef({ x: 0, y: 0, active: false, locked: false, armed: false, timer: 0, id: -1 });

  const canReact = !msg.mine && !!msg.rid;
  const glyph = REACTIONS.find((r) => r.key === msg.react)?.glyph;

  const setX = (x: number, animate: boolean) => {
    const b = row.current;
    const h = hint.current;
    if (!b || !h) return;
    b.style.transition = animate ? 'transform 0.34s cubic-bezier(0.05, 0.7, 0.1, 1)' : 'none';
    b.style.transform = x ? `translateX(${x}px)` : '';
    const k = Math.min(x / 56, 1);
    h.style.opacity = String(k);
    h.style.transform = `translateY(-50%) scale(${0.6 + 0.4 * k})`;
  };

  const clearTimer = () => {
    window.clearTimeout(st.current.timer);
    st.current.timer = 0;
  };

  const down = (e: React.PointerEvent) => {
    if (e.pointerType === 'mouse') return;
    const s = st.current;
    s.x = e.clientX;
    s.y = e.clientY;
    s.active = true;
    s.locked = false;
    s.armed = false;
    s.id = e.pointerId;
    clearTimer();
    if (canReact) {
      s.timer = window.setTimeout(() => {
        s.active = false;
        window.getSelection()?.removeAllRanges();
        if (body.current) onPick(msg, body.current.getBoundingClientRect());
        navigator.vibrate?.(8);
      }, LONG);
    }
  };

  const move = (e: React.PointerEvent) => {
    const s = st.current;
    if (!s.active || e.pointerId !== s.id) return;
    const dx = e.clientX - s.x;
    const dy = e.clientY - s.y;
    if (!s.locked) {
      if (Math.abs(dx) > 8 || Math.abs(dy) > 8) clearTimer();
      if (Math.abs(dy) > 10 && Math.abs(dy) > Math.abs(dx)) {
        s.active = false;
        return;
      }
      if (dx > 10 && dx > Math.abs(dy) * 1.2) {
        s.locked = true;
        try {
          (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
        } catch {
          /* capture can fail on cancelled pointers */
        }
      } else return;
    }
    const x = dx > 0 ? soft(dx - 10) : 0;
    setX(x, false);
    const armed = dx - 10 >= ARM;
    if (armed && !s.armed) navigator.vibrate?.(8);
    s.armed = armed;
  };

  const up = (e: React.PointerEvent) => {
    const s = st.current;
    if (e.pointerId !== s.id) return;
    clearTimer();
    const fire = s.locked && s.armed;
    s.active = false;
    s.locked = false;
    s.armed = false;
    setX(0, true);
    if (fire) onReply(msg);
  };

  return (
    <div className={`relative flex ${msg.mine ? 'justify-end' : 'justify-start'} ${glyph ? 'mb-3' : ''}`} data-mid={msg.id}>
      <div ref={hint} className="pointer-events-none absolute left-1 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-full bg-surface2 text-accent-text" style={{ opacity: 0 }} aria-hidden>
        <CornerUpLeft size={16} />
      </div>
      <div
        ref={row}
        onPointerDown={down}
        onPointerMove={move}
        onPointerUp={up}
        onPointerCancel={up}
        onContextMenu={(e) => e.preventDefault()}
        className={`group relative flex max-w-[86%] items-center gap-1 ${msg.mine ? 'flex-row-reverse' : ''}`}
        style={{ touchAction: 'pan-y' }}
      >
        <div className="anim-pop relative min-w-0">
          <div
            ref={body}
            className={`bubble whitespace-pre-wrap break-words rounded-[18px] px-4 py-2.5 text-[15px] leading-[1.45] transition-shadow ${
              msg.mine ? 'rounded-br-md bg-accent text-accent-ink' : 'rounded-bl-md bg-surface2'
            } ${msg.failed ? '!bg-danger-soft !text-danger line-through opacity-80' : ''} ${flash ? 'anim-flash' : ''}`}
          >
            {msg.quote && (
              <button
                type="button"
                onClick={() => onJump(msg.quote!.id)}
                className={`mb-1.5 block w-full rounded-[10px] border-l-[3px] px-2.5 py-1.5 text-left text-[13px] leading-snug no-underline ${
                  msg.mine ? 'border-accent-ink/70 bg-black/15 text-accent-ink' : 'border-accent bg-ground/70 text-fg'
                }`}
              >
                <span className={`block text-xs font-semibold ${msg.mine ? '' : 'text-accent-text'}`}>{msg.quote.who === 'you' ? 'You' : 'Stranger'}</span>
                <span className="line-clamp-2 break-words opacity-90">{msg.quote.text}</span>
              </button>
            )}
            {msg.text}
          </div>
          {status && (
            <div className={`flex items-center justify-end gap-1 pr-1 text-[11.5px] leading-none transition-colors duration-300 ${glyph ? 'mt-4' : 'mt-1'} ${status === 'seen' ? 'text-accent-text' : 'text-muted'}`}>
              {status === 'seen' ? <CheckCheck size={14} strokeWidth={2.2} key="s" className="anim-pop" /> : <Check size={14} strokeWidth={2.2} key="n" />}
              <span>{status === 'seen' ? 'Seen' : 'Sent'}</span>
            </div>
          )}
          {glyph && (
            <span key={msg.react} className={`anim-pop absolute -bottom-3.5 flex h-6 min-w-6 items-center justify-center rounded-full border border-line bg-surface px-1.5 text-[13px] leading-none shadow-sm ${msg.mine ? 'right-2' : 'left-2'}`}>
              {glyph}
            </span>
          )}
        </div>
        <span className="hidden shrink-0 items-center gap-0.5 opacity-0 transition-opacity duration-200 [@media(hover:hover)]:flex [@media(hover:hover)]:group-hover:opacity-100">
          <button type="button" onClick={() => onReply(msg)} aria-label="Reply" className="flex h-8 w-8 items-center justify-center rounded-full text-muted transition-colors hover:bg-surface2 hover:text-fg">
            <CornerUpLeft size={16} />
          </button>
          {canReact && (
            <button type="button" onClick={() => body.current && onPick(msg, body.current.getBoundingClientRect())} aria-label="React" className="flex h-8 w-8 items-center justify-center rounded-full text-muted transition-colors hover:bg-surface2 hover:text-fg">
              <SmilePlus size={16} />
            </button>
          )}
        </span>
      </div>
    </div>
  );
}

export default memo(Bubble);
