import { useEffect, useState } from 'react';
import { ArrowRight, EyeOff, Shuffle, Trash2, UserRound, Zap } from 'lucide-react';
import { Footer, Header } from '../components/chrome';
import { Count, LinkBtn, Reveal } from '../components/ui';
import { getOnline } from '../lib/api';

function useOnline() {
  const [n, setN] = useState<number | null>(null);
  useEffect(() => {
    let live = true;
    const tick = () => getOnline().then((v) => live && v !== null && setN(v));
    tick();
    const id = window.setInterval(tick, 6000);
    return () => {
      live = false;
      window.clearInterval(id);
    };
  }, []);
  return n;
}

const features = [
  { icon: EyeOff, title: 'No account', text: 'No sign up, no name, no email. Open the page and start talking.' },
  { icon: Trash2, title: 'Nothing is saved', text: 'When either person leaves, the whole chat is deleted for good.' },
  { icon: Shuffle, title: 'Instant match', text: 'Tap start and you are paired with someone new in seconds.' },
];

export default function Home() {
  const online = useOnline();
  return (
    <div className="flex min-h-[100dvh] flex-col">
      <Header />
      <main className="mx-auto w-full max-w-6xl flex-1 px-5">
        <section className="grid items-center gap-10 pb-10 pt-6 md:grid-cols-[1.1fr_0.9fr] md:gap-12 md:pb-24 md:pt-12">
          <div className="anim-rise">
            <span className="chip h-9 px-4">
              <span className={`h-2 w-2 rounded-full bg-online ${online ? 'live-dot' : ''}`} />
              <span>{online ? <><Count n={online} /> online now</> : 'Live now'}</span>
            </span>
            <h1 className="mt-6 text-[40px] font-extrabold leading-[1.08] tracking-tight sm:text-5xl md:text-6xl">
              Talk to a stranger.
              <br />
              <span className="text-accent">Leave no trace.</span>
            </h1>
            <p className="mt-5 max-w-lg text-lg leading-relaxed text-muted">
              Addaly is a free anonymous chat site. It pairs you with a random person for a quick text chat. No account, no history. The moment you leave, it is gone.
            </p>
            <div className="mt-8 grid max-w-md gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,10.5rem),1fr))]">
              <LinkBtn href="/chat" size="lg" className="gap-2">
                Start chatting
                <ArrowRight size={20} />
              </LinkBtn>
              <LinkBtn href="/rules" variant="ghost" size="lg">Read the rules</LinkBtn>
            </div>
          </div>

          <div className="anim-rise card relative mx-auto w-full max-w-md p-4" style={{ animationDelay: '120ms', boxShadow: '0 6px 16px -12px rgb(var(--shadow) / 0.28)' }} aria-hidden>
            <div className="flex items-center gap-3 border-b border-line pb-3">
              <div className="flex h-9 w-9 items-center justify-center rounded-full bg-accent-soft text-accent-text"><UserRound size={18} /></div>
              <div className="leading-tight">
                <div className="text-sm font-semibold">Stranger</div>
                <div className="flex items-center gap-1.5 text-xs text-muted"><span className="h-1.5 w-1.5 rounded-full bg-online" />Online</div>
              </div>
            </div>
            <div className="flex flex-col gap-2 py-4 text-sm">
              <div className="w-fit max-w-[80%] rounded-[18px] rounded-bl-md bg-surface2 px-4 py-2.5">Hey, where are you from?</div>
              <div className="ml-auto w-fit max-w-[80%] rounded-[18px] rounded-br-md bg-accent px-4 py-2.5 text-accent-ink">Sylhet. You?</div>
              <div className="w-fit max-w-[80%] rounded-[18px] rounded-bl-md bg-surface2 px-4 py-2.5">Nice! Just chilling tonight.</div>
              <div className="flex h-[38px] w-fit items-center gap-1.5 rounded-[18px] rounded-bl-md bg-surface2 px-4">
                {[0, 1, 2].map((i) => (
                  <span key={i} className="anim-dot h-1.5 w-1.5 rounded-full bg-muted" style={{ animationDelay: `${i * 160}ms` }} />
                ))}
              </div>
            </div>
            <div className="flex h-12 items-center rounded-full border border-line px-4 text-sm text-muted">Write a message</div>
          </div>
        </section>

        <section className="grid gap-4 pb-12 md:grid-cols-3">
          {features.map(({ icon: Icon, title, text }, i) => (
            <Reveal key={title} delay={i * 90}>
              <div className="card h-full p-6">
                <div className="mb-4 flex h-11 w-11 items-center justify-center rounded-[14px] bg-accent-soft text-accent-text">
                  <Icon size={22} />
                </div>
                <h3 className="text-lg font-bold">{title}</h3>
                <p className="mt-2 leading-relaxed text-muted">{text}</p>
              </div>
            </Reveal>
          ))}
        </section>

        <Reveal>
          <section className="card mb-12 flex flex-col items-start justify-between gap-5 p-7 sm:flex-row sm:items-center">
            <div className="flex items-start gap-4">
              <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[14px] bg-accent-soft text-accent-text"><Zap size={22} /></div>
              <div>
                <h3 className="text-lg font-bold">Ready when you are</h3>
                <p className="mt-1 text-muted">Be kind, keep it safe, and never share private details.</p>
              </div>
            </div>
            <LinkBtn href="/chat" size="md" className="shrink-0">Start chatting</LinkBtn>
          </section>
        </Reveal>
      </main>
      <Footer />
    </div>
  );
}
