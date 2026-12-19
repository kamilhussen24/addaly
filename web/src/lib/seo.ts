const titles: Record<string, string> = {
  '/': 'Addaly: Anonymous Random Chat With Strangers',
  '/chat': 'Start Chatting | Addaly',
  '/rules': 'Chat Rules | Addaly',
  '/privacy': 'Privacy Policy | Addaly',
  '/terms': 'Terms of Use | Addaly',
  '/contact': 'Contact | Addaly',
};

export function pageTitle(path: string): string {
  if (path.startsWith('/admin')) return 'Admin | Addaly';
  return titles[path] ?? 'Page not found | Addaly';
}
