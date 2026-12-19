import { useCallback, useEffect, useRef, useState } from 'react';
import { takeTurnstileToken } from './turnstile';
import { verifyHuman } from './api';

export type Phase = 'connecting' | 'searching' | 'chatting' | 'ended' | 'offline' | 'banned' | 'blocked';
export type EndReason = 'stranger' | 'self' | 'reported' | 'check';

export interface Quote {
  id: number;
  who: 'you' | 'stranger';
  text: string;
}

export interface Msg {
  id: number;
  rid?: number; // the id the stranger gave this message, used for replies and reactions
  mine: boolean;
  text: string;
  failed?: boolean;
  quote?: Quote;
  react?: string; // on a stranger message this is my reaction, on my message it is theirs
}

export const REACTIONS = [
  { key: 'like', glyph: '\u{1F44D}', label: 'Like' },
  { key: 'laugh', glyph: '\u{1F602}', label: 'Haha' },
  { key: 'love', glyph: '\u2764\uFE0F', label: 'Love' },
  { key: 'wow', glyph: '\u{1F62E}', label: 'Wow' },
  { key: 'sad', glyph: '\u{1F622}', label: 'Sad' },
  { key: 'thanks', glyph: '\u{1F64F}', label: 'Thanks' },
] as const;

interface Options {
  siteKey: string;
  passed: boolean;
  theme: 'dark' | 'light';
  challengeBox: React.RefObject<HTMLDivElement>;
}

// remembers that the page already reloaded once for the human check, so it never loops
function reloadFlag(op: 'get' | 'set' | 'clear'): boolean {
  try {
    if (op === 'set') sessionStorage.setItem('addaly-vr', '1');
    else if (op === 'clear') sessionStorage.removeItem('addaly-vr');
    else return !!sessionStorage.getItem('addaly-vr');
  } catch {
    return op === 'get';
  }
  return false;
}

const MAX_MSGS = 300;
const KEY = 'addaly.s';

interface Saved {
  tok: string;
  msgs: Msg[];
  idc: number;
}

// A running chat lives in this tab only, so a refresh or a network drop can pick it up again.
function loadSaved(): Saved | null {
  try {
    const r = sessionStorage.getItem(KEY);
    if (!r) return null;
    const o = JSON.parse(r) as Saved;
    if (o && typeof o.tok === 'string' && Array.isArray(o.msgs)) return o;
  } catch {
    /* ignore */
  }
  return null;
}

function saveSess(tok: string, msgs: Msg[], idc: number) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ tok, msgs: msgs.slice(-100), idc }));
  } catch {
    /* ignore */
  }
}

function clearSess() {
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    /* ignore */
  }
}

function newTok() {
  const b = new Uint8Array(18);
  crypto.getRandomValues(b);
  return Array.from(b, (x) => x.toString(36).padStart(2, '0')).join('').slice(0, 32);
}

export function useChat({ siteKey, passed, theme, challengeBox }: Options) {
  const saved = useRef<Saved | null | undefined>(undefined);
  if (saved.current === undefined) saved.current = loadSaved();
  const [phase, setPhase] = useState<Phase>('connecting');
  const [msgs, setMsgs] = useState<Msg[]>(() => saved.current?.msgs ?? []);
  const [reason, setReason] = useState<EndReason>('stranger');
  const [reconnecting, setReconnecting] = useState(false);
  const [peerAway, setPeerAway] = useState(false);
  const [seenId, setSeenId] = useState(0); // the newest of my messages the stranger has seen
  const seenSent = useRef(0);
  const recTimer = useRef<number>();
  const awayTimer = useRef<number>();
  // a short drop is not shown at all; only a break of more than 3 seconds is
  const markRec = useCallback((on: boolean) => {
    if (on) {
      if (recTimer.current) return; // already counting
      recTimer.current = window.setTimeout(() => setReconnecting(true), 3000);
    } else {
      window.clearTimeout(recTimer.current);
      recTimer.current = undefined;
      setReconnecting(false);
    }
  }, []);
  const markAway = useCallback((on: boolean) => {
    if (on) {
      if (awayTimer.current) return;
      awayTimer.current = window.setTimeout(() => setPeerAway(true), 3000);
    } else {
      window.clearTimeout(awayTimer.current);
      awayTimer.current = undefined;
      setPeerAway(false);
    }
  }, []);
  const [typing, setTyping] = useState(false);
  const [online, setOnline] = useState<number | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const ws = useRef<WebSocket | null>(null);
  const alive = useRef(true);
  const verified = useRef(false);
  const passedRef = useRef(passed);
  const wantSearch = useRef(true);
  const idRef = useRef(saved.current?.idc ?? 0);
  const tok = useRef(saved.current?.tok ?? newTok());
  const wantResume = useRef(!!saved.current);
  const phaseRef = useRef<Phase>('connecting');
  const themeRef = useRef(theme);
  themeRef.current = theme;
  const typingSent = useRef(false);
  const typingTimer = useRef<number>();
  const remoteTimer = useRef<number>();
  const pingTimer = useRef<number>();
  const retryTimer = useRef<number>();
  const retries = useRef(0);
  const downSince = useRef(0);
  const rx = useRef(0);
  const connectRef = useRef<() => void>(() => undefined);

  const setPhaseBoth = useCallback((p: Phase) => {
    phaseRef.current = p;
    setPhase(p);
  }, []);

  const raw = useCallback((o: Record<string, unknown>) => {
    const s = ws.current;
    if (s && s.readyState === WebSocket.OPEN) s.send(JSON.stringify(o));
  }, []);

  const flash = useCallback((text: string) => {
    setNotice(text);
    window.setTimeout(() => setNotice((n) => (n === text ? null : n)), 3200);
  }, []);

  const find = useCallback(async () => {
    if (!verified.current && !passedRef.current && siteKey && challengeBox.current) {
      try {
        const ts = await takeTurnstileToken(siteKey, challengeBox.current, themeRef.current);
        const pass = await verifyHuman(ts);
        passedRef.current = true;
        raw({ t: 'find', pass, k: tok.current });
      } catch {
        flash('Security check failed. Please try again.');
        setReason('check');
        setPhaseBoth('ended');
      }
      return;
    }
    raw({ t: 'find', k: tok.current });
  }, [siteKey, challengeBox, raw, flash, setPhaseBoth]);

  const stopTyping = useCallback(() => {
    window.clearTimeout(typingTimer.current);
    if (typingSent.current) {
      typingSent.current = false;
      raw({ t: 'typing', v: false });
    }
  }, [raw]);

  const onMessage = useCallback(
    (ev: MessageEvent) => {
      let m: { t: string; d?: string; v?: boolean; n?: number; i?: number; c?: string; r?: number; o?: boolean; m?: number; e?: string };
      try {
        m = JSON.parse(ev.data);
      } catch {
        return;
      }
      switch (m.t) {
        case 'hello':
          retries.current = 0;
          downSince.current = 0;
          setOnline(m.n ?? null);
          if (wantResume.current) {
            wantResume.current = false;
            wantSearch.current = false;
            raw({ t: 'resume', k: tok.current });
          } else if (wantSearch.current) {
            wantSearch.current = false;
            setPhaseBoth('searching');
            void find();
          } else {
            setPhaseBoth('ended');
          }
          break;
        case 'online':
          setOnline(m.n ?? null);
          break;
        case 'resumed':
          verified.current = true;
          markRec(false);
          markAway(false);
          setPhaseBoth('chatting');
          break;
        case 'peer':
          markAway(m.v === false);
          if (m.v === false) setTyping(false);
          break;
        case 'searching':
          verified.current = true;
          setPhaseBoth('searching');
          break;
        case 'matched':
          setSeenId(0);
          seenSent.current = 0;
          verified.current = true;
          reloadFlag('clear');
          setMsgs([]);
          setTyping(false);
          markAway(false);
          setPhaseBoth('chatting');
          break;
        case 'left':
          setSeenId(0);
          seenSent.current = 0;
          window.clearTimeout(remoteTimer.current);
          setTyping(false);
          typingSent.current = false;
          setMsgs([]);
          markAway(false);
          setReason('stranger');
          setPhaseBoth('ended');
          break;
        case 'msg': {
          window.clearTimeout(remoteTimer.current);
          setTyping(false);
          const id = ++idRef.current;
          const rid = m.i;
          const text = m.d ?? '';
          const ref = m.r;
          const ownRef = !!m.o;
          setMsgs((l) => {
            let quote: Quote | undefined;
            if (ref) {
              const t = ownRef ? l.find((x) => !x.mine && x.rid === ref) : l.find((x) => x.mine && x.id === ref);
              if (t) quote = { id: t.id, who: t.mine ? 'you' : 'stranger', text: t.text.slice(0, 120) };
            }
            return [...l.slice(-(MAX_MSGS - 1)), { id, rid, mine: false, text, quote }];
          });
          break;
        }
        case 'seen':
          { const sid = m.m; if (typeof sid === 'number') setSeenId((v) => Math.max(v, sid)); }
          break;
        case 'react':
          setMsgs((l) => l.map((x) => (x.mine && x.id === m.m ? { ...x, react: m.e || undefined } : x)));
          break;
        case 'typing':
          window.clearTimeout(remoteTimer.current);
          setTyping(!!m.v);
          if (m.v) remoteTimer.current = window.setTimeout(() => setTyping(false), 5000);
          break;
        case 'blocked':
          setMsgs((l) => l.map((x) => (x.id === m.i ? { ...x, failed: true } : x)));
          flash('That message was not sent. It has a blocked word, link, phone number or email.');
          break;
        case 'rate':
          flash('You are sending messages too fast.');
          break;
        case 'banned':
          wantSearch.current = false;
          setPhaseBoth('banned');
          break;
        case 'error':
          if (m.c === 'verify') {
            verified.current = false;
            passedRef.current = false;
            // the check was switched on after this page loaded: reload once to pick it up
            if (!reloadFlag('get')) {
              reloadFlag('set');
              window.location.reload();
              return;
            }
            flash('Security check failed. Please try again.');
            setReason('check');
            setPhaseBoth('ended');
          } else if (m.c === 'resume') {
            setMsgs([]);
            markRec(false);
            markAway(false);
            setReason('stranger');
            setPhaseBoth('ended');
          } else if (m.c === 'region') {
            wantSearch.current = false;
            wantResume.current = false;
            setPhaseBoth('blocked');
          }
          break;
      }
    },
    [find, flash, setPhaseBoth, siteKey],
  );

  // called when a socket is gone, whether the browser told us or we found it dead
  const dropSocket = useCallback(
    (s: WebSocket) => {
      window.clearInterval(pingTimer.current);
      if (ws.current === s) ws.current = null;
      const p = phaseRef.current;
      if (!alive.current || p === 'banned' || p === 'blocked') return;
      verified.current = false;
      setTyping(false);
      if (!downSince.current) downSince.current = Date.now();
      const down = Date.now() - downSince.current;
      if (p === 'chatting') {
        if (down > 47000) {
          wantResume.current = false;
          markRec(false);
          setMsgs([]);
          setPhaseBoth('offline');
          return;
        }
        // keep the chat on screen and try to pick it up again
        wantResume.current = true;
        markRec(true);
      } else {
        if (p === 'searching') wantSearch.current = true;
        setPhaseBoth(down > 8000 ? 'offline' : 'connecting');
      }
      if (document.visibilityState === 'hidden') return; // the page asks again when it is shown
      const wait = Math.min(5000, 300 * 2 ** Math.min(retries.current++, 4));
      window.clearTimeout(retryTimer.current);
      retryTimer.current = window.setTimeout(() => connectRef.current(), wait);
    },
    [setPhaseBoth],
  );

  const connect = useCallback(() => {
    if (!alive.current) return;
    if (ws.current && ws.current.readyState <= WebSocket.OPEN) return;
    const url = `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`;
    const s = new WebSocket(url);
    ws.current = s;
    s.onmessage = (ev) => {
      rx.current++;
      onMessage(ev);
    };
    s.onopen = () => {
      window.clearInterval(pingTimer.current);
      pingTimer.current = window.setInterval(() => raw({ t: 'ping' }), 25000);
    };
    s.onclose = () => dropSocket(s);
  }, [onMessage, raw, dropSocket]);
  connectRef.current = connect;

  useEffect(() => {
    alive.current = true;
    connect();
    // after the tab was in the background or the network came back, make sure the link is alive
    const check = () => {
      const p = phaseRef.current;
      if (!alive.current || p === 'banned' || p === 'blocked') return;
      const sock = ws.current;
      if (!sock || sock.readyState > WebSocket.OPEN) {
        retries.current = 0;
        window.clearTimeout(retryTimer.current);
        connectRef.current();
        return;
      }
      if (sock.readyState === WebSocket.OPEN) {
        const before = rx.current;
        raw({ t: 'ping' });
        window.setTimeout(() => {
          if (ws.current === sock && rx.current === before) {
            sock.onclose = null;
            sock.onmessage = null;
            try {
              sock.close();
            } catch {
              /* ignore */
            }
            dropSocket(sock);
          }
        }, 3500);
      }
    };
    const onVisible = () => document.visibilityState === 'visible' && check();
    document.addEventListener('visibilitychange', onVisible);
    window.addEventListener('online', check);
    window.addEventListener('pageshow', check);
    return () => {
      alive.current = false;
      document.removeEventListener('visibilitychange', onVisible);
      window.removeEventListener('online', check);
      window.removeEventListener('pageshow', check);
      window.clearTimeout(retryTimer.current);
      window.clearTimeout(typingTimer.current);
      window.clearTimeout(remoteTimer.current);
      window.clearInterval(pingTimer.current);
      if (phaseRef.current === 'chatting') raw({ t: 'leave' });
      clearSess();
      ws.current?.close();
      ws.current = null;
    };
  }, [connect, raw, dropSocket]);

  useEffect(() => {
    if (phase === 'chatting') saveSess(tok.current, msgs, idRef.current);
    else if (phase !== 'connecting') clearSess();
  }, [phase, msgs]);

  // tell the stranger which of their messages I have seen, only while this page is visible
  useEffect(() => {
    const tell = () => {
      if (phaseRef.current !== 'chatting' || document.visibilityState !== 'visible') return;
      if (!ws.current || ws.current.readyState !== WebSocket.OPEN) return;
      let last = 0;
      for (let i = msgs.length - 1; i >= 0; i--) {
        if (!msgs[i].mine && msgs[i].rid) {
          last = msgs[i].rid!;
          break;
        }
      }
      if (last > seenSent.current) {
        seenSent.current = last;
        raw({ t: 'seen', m: last });
      }
    };
    tell();
    document.addEventListener('visibilitychange', tell);
    window.addEventListener('focus', tell);
    return () => {
      document.removeEventListener('visibilitychange', tell);
      window.removeEventListener('focus', tell);
    };
  }, [msgs, phase, raw]);

  const send = useCallback(
    (text: string, reply?: Msg | null) => {
      const t = text.trim();
      if (!t || phaseRef.current !== 'chatting') return false;
      if (!ws.current || ws.current.readyState !== WebSocket.OPEN) {
        flash('Reconnecting, please wait a moment.');
        return false;
      }
      const id = ++idRef.current;
      let quote: Quote | undefined;
      let ref: { r?: number; o?: boolean } = {};
      if (reply) {
        quote = { id: reply.id, who: reply.mine ? 'you' : 'stranger', text: reply.text.slice(0, 120) };
        if (reply.mine) ref = { r: reply.id, o: true };
        else if (reply.rid) ref = { r: reply.rid, o: false };
      }
      setMsgs((l) => [...l.slice(-(MAX_MSGS - 1)), { id, mine: true, text: t, quote }]);
      stopTyping();
      raw({ t: 'msg', d: t, i: id, ...ref });
      return true;
    },
    [raw, stopTyping, flash],
  );

  const reactTo = useCallback(
    (msg: Msg, key: string) => {
      if (msg.mine || !msg.rid || phaseRef.current !== 'chatting') return;
      const next = msg.react === key ? undefined : key;
      setMsgs((l) => l.map((x) => (x.id === msg.id ? { ...x, react: next } : x)));
      raw({ t: 'react', m: msg.rid, e: next ?? '' });
    },
    [raw],
  );

  const onInput = useCallback(() => {
    if (phaseRef.current !== 'chatting') return;
    if (!typingSent.current) {
      typingSent.current = true;
      raw({ t: 'typing', v: true });
    }
    window.clearTimeout(typingTimer.current);
    typingTimer.current = window.setTimeout(stopTyping, 2500);
  }, [raw, stopTyping]);

  const startNew = useCallback(() => {
    setMsgs([]);
    setTyping(false);
    if (ws.current && ws.current.readyState === WebSocket.OPEN) {
      setPhaseBoth('searching');
      void find();
    } else {
      wantSearch.current = true;
      setPhaseBoth('connecting');
      retries.current = 0;
      downSince.current = 0;
      window.clearTimeout(retryTimer.current);
      connect();
    }
  }, [connect, find, setPhaseBoth]);

  const next = useCallback(() => {
    stopTyping();
    setMsgs([]);
    setTyping(false);
    setPhaseBoth('searching');
    raw({ t: 'next' });
  }, [raw, setPhaseBoth, stopTyping]);

  const leave = useCallback(() => {
    stopTyping();
    raw({ t: 'leave' });
    setTyping(false);
    setMsgs([]);
    setReason('self');
    setPhaseBoth('ended');
  }, [raw, setPhaseBoth, stopTyping]);

  const report = useCallback(() => {
    raw({ t: 'report' });
    setTyping(false);
    setMsgs([]);
    setReason('reported');
    setPhaseBoth('ended');
    flash('Thanks, the stranger was reported.');
  }, [raw, flash, setPhaseBoth]);

  return { phase, reason, msgs, typing, online, notice, reconnecting, peerAway, seenId, send, reactTo, onInput, startNew, next, leave, report };
}
