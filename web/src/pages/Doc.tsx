import { ReactNode, useEffect, useState } from 'react';
import { getConfig } from '../lib/api';
import { Mail } from 'lucide-react';
import { Footer, Header } from '../components/chrome';
import { LinkBtn } from '../components/ui';

function Page({ title, updated, children }: { title: string; updated?: string; children: ReactNode }) {
  return (
    <div className="flex min-h-[100dvh] flex-col">
      <Header />
      <main className="anim-page mx-auto w-full max-w-3xl flex-1 px-5 py-8 md:py-12">
        <h1 className="text-4xl font-extrabold tracking-tight">{title}</h1>
        {updated && <p className="mt-2 text-sm text-muted">Last updated {updated}</p>}
        <div className="mt-8 space-y-8">{children}</div>
      </main>
      <Footer />
    </div>
  );
}

function Block({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="card p-6">
      <h2 className="text-lg font-bold">{title}</h2>
      <div className="mt-3 space-y-3 leading-relaxed text-muted">{children}</div>
    </section>
  );
}

const UPDATED = 'December 2026';

export function Privacy() {
  return (
    <Page title="Privacy Policy" updated={UPDATED}>
      <Block title="What we do not collect">
        <p>Addaly has no accounts. We do not ask for your name, email, phone number or any profile information.</p>
        <p>Chat messages are passed between two people in memory only. They are never written to a database or a file, and they are gone the moment either person leaves.</p>
      </Block>
      <Block title="What we briefly handle">
        <p>To stop abuse we use your IP address in memory only, in a hashed form, for rate limits and temporary bans. It is not stored on disk and is not linked to any chat.</p>
        <p>We keep anonymous totals such as the number of chats per day and the number of blocked messages, so we can run the service. These totals contain no personal data.</p>
      </Block>
      <Block title="Security checks and cookies">
        <p>Cloudflare protects Addaly from bots and attacks, and may run a security check before chatting. Cloudflare has its own privacy policy.</p>
        <p>We store your theme choice in your browser. The admin area uses a session cookie for the site owner only.</p>
      </Block>
      <Block title="Your responsibility">
        <p>Strangers can see everything you type. Do not share passwords, financial details, your address or other private information.</p>
      </Block>
    </Page>
  );
}

export function Terms() {
  return (
    <Page title="Terms of Use" updated={UPDATED}>
      <Block title="Using Addaly">
        <p>Addaly is a free service for anonymous text chat. You must be at least 18 years old, or the age of majority where you live, to use it.</p>
        <p>You use Addaly at your own risk. We cannot control what strangers say, and we cannot guarantee the service is always available.</p>
      </Block>
      <Block title="Not allowed">
        <p>Harassment, hate, threats, sexual content involving minors, scams, spam, advertising, illegal activity and any attempt to break or overload the service are not allowed.</p>
        <p>We may block messages, links or connections, and may ban abusive users at any time without notice.</p>
      </Block>
      <Block title="No warranty">
        <p>The service is provided as it is. To the extent allowed by law, we are not liable for anything that happens because of a chat with another user.</p>
      </Block>
    </Page>
  );
}

export function Rules() {
  const rules = [
    ['Be respectful', 'Treat the other person the way you want to be treated.'],
    ['Stay private', 'Never share your real name, address, phone number or money details.'],
    ['No spam or links', 'Ads, scams and unwanted links are blocked and can get you banned.'],
    ['Keep it clean', 'No sexual content, hate or threats. Minors must not use Addaly.'],
    ['Report bad behavior', 'Use the flag button. Repeated reports pause the offender automatically.'],
  ];
  return (
    <Page title="Community Rules">
      <div className="grid gap-4">
        {rules.map(([t, d], i) => (
          <section key={t} className="card flex items-start gap-4 p-5">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[14px] bg-accent-soft text-sm font-bold text-accent-text">{i + 1}</div>
            <div>
              <h2 className="text-lg font-bold leading-tight">{t}</h2>
              <p className="mt-1 leading-relaxed text-muted">{d}</p>
            </div>
          </section>
        ))}
      </div>
    </Page>
  );
}

export function Contact() {
  const [email, setEmail] = useState('');
  useEffect(() => {
    getConfig().then((c) => setEmail(c.contactEmail));
  }, []);
  return (
    <Page title="Contact">
      <Block title="Get in touch">
        <p>Found a bug, want to report abuse or have a question? Send us a message and we will reply as soon as we can.</p>
        {email ? (
          <a href={`mailto:${email}`} data-ripple className="btn-primary relative mt-2 h-12 gap-2 px-5 text-[15px]">
            <Mail size={18} />
            {email}
          </a>
        ) : (
          <p>Contact details will be added soon.</p>
        )}
      </Block>
    </Page>
  );
}

export function NotFound() {
  return (
    <Page title="Page not found">
      <Block title="This page does not exist">
        <p>The link may be broken or the page may have moved.</p>
        <LinkBtn href="/" className="mt-2">Go home</LinkBtn>
      </Block>
    </Page>
  );
}
