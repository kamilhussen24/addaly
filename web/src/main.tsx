import { StrictMode, useEffect } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/inter';
import './styles.css';
import { usePath } from './lib/router';
import { installRipple } from './lib/ripple';
import { pageTitle } from './lib/seo';
import Home from './pages/Home';
import Chat from './pages/Chat';
import Admin from './pages/admin/Admin';
import { Contact, NotFound, Privacy, Rules, Terms } from './pages/Doc';

installRipple();

function App() {
  const path = usePath().replace(/\/+$/, '') || '/';
  useEffect(() => {
    document.title = pageTitle(path);
  }, [path]);
  switch (path) {
    case '/': return <Home />;
    case '/chat': return <Chat />;
    case '/privacy': return <Privacy />;
    case '/terms': return <Terms />;
    case '/rules': return <Rules />;
    case '/contact': return <Contact />;
    case '/admin':
    case '/admin/blocklist': return <Admin />;
    default: return <NotFound />;
  }
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
