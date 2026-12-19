# Addaly

Anonymous random text chat. Press start, get matched with a stranger, talk. No sign up, no database, nothing saved.

Addaly is a single Go binary with the React frontend embedded inside it. You copy one file to a server, run it, and the whole site works.

---

## Contents

- [Features](#features)
- [How it works](#how-it-works)
- [Tech stack](#tech-stack)
- [Project structure](#project-structure)
- [Quick start for development](#quick-start-for-development)
- [Build for production](#build-for-production)
- [Deploy on a Linux server](#deploy-on-a-linux-server)
- [Publish with Cloudflare Tunnel](#publish-with-cloudflare-tunnel)
- [Configuration](#configuration)
- [Admin panel](#admin-panel)
- [Human check with Cloudflare Turnstile](#human-check-with-cloudflare-turnstile)
- [Updating](#updating)
- [Privacy](#privacy)
- [Customizing](#customizing)
- [Testing](#testing)
- [Troubleshooting](#troubleshooting)
- [License](#license)

---

## Features

**Chat**
- One to one anonymous text chat with real time delivery over WebSocket
- Fast matching, with a memory of the last 5 partners so you are not matched with the same person again and again
- Typing indicator, message replies and emoji reactions
- Sent and Seen status under your last message
- Online counter that updates about once a second
- Short connection drops are hidden. Longer ones show Reconnecting for you and Away for the stranger, and a dropped chat is held for 45 seconds so it can resume
- Next button to move on, report button for abuse
- Dark and light themes, mobile first layout, reduced motion respected

**Safety**
- Content filter for links, phone numbers, email addresses and a word list
- Report system with automatic 15 minute pauses
- Rate limits for messages and for new connections
- Limit of connections per IP address
- Optional human check with Cloudflare Turnstile, passed once, then remembered for 7 days with a signed cookie
- Optional country limit, set from the admin panel

**Admin panel**
- Live stats, daily totals, server load and memory
- Blocklist editor, region switch, human check switch, auto pause switch
- Password protected, works well on a phone

**Operations**
- One binary, no database, no external services needed to run
- Settings and anonymous daily totals are kept in small JSON files
- Health check endpoint at `/healthz`
- Search engine friendly pages, sitemap and robots file generated from your site address

---

## How it works

```
Browser (React)  <--- WebSocket --->  Go server (in memory hub)
                                           |
                                           +-- waiting list and pairing
                                           +-- content filter and rate limits
                                           +-- admin API, settings, daily stats (JSON files)
```

- Everything about chats lives in memory. When both people leave, the messages are gone.
- The hub keeps a waiting list. A new person is paired with the first waiting person who is not one of their recent partners. If nobody else is waiting for 10 seconds, recent partners can be paired again.
- Each browser tab holds a private session token, so a refresh or a short network drop resumes the same chat.
- The Go server serves the website files too, so there is nothing else to host.

---

## Tech stack

| Part | Technology |
| --- | --- |
| Server | Go 1.24, `github.com/coder/websocket` |
| Frontend | React 18, TypeScript, Vite |
| Styling | Tailwind CSS 3 |
| Icons | Lucide |
| Human check | Cloudflare Turnstile, optional |
| Process manager | systemd |

---

## Project structure

```
addaly/
├── server/                 Go backend
│   ├── main.go             entry point, routes, environment settings
│   ├── hub.go              matching, chat sessions, WebSocket handling
│   ├── filter.go           content filter
│   ├── bans.go             report counting and temporary pauses
│   ├── admin.go            admin API and login
│   ├── settings.go         admin settings stored as JSON
│   ├── stats.go            anonymous daily totals
│   ├── turnstile.go        Cloudflare Turnstile verification
│   ├── pass.go             signed pass cookie for the human check
│   ├── seo.go, static.go   page serving, sitemap, robots
│   ├── sysinfo.go          CPU and memory numbers for the admin panel
│   └── *_test.go           tests
├── web/                    React frontend
│   ├── src/pages/          Home, Chat, Doc pages, Admin
│   ├── src/components/     shared UI parts
│   └── src/lib/            chat logic, API client, theme, router
├── install.sh              installer and updater for a Linux server
├── .env.example            all settings with explanations
└── LICENSE                 MIT
```

---

## Quick start for development

You need **Go 1.24 or newer** and **Node.js 20 or newer**.

```bash
git clone https://github.com/kamilhussen24/addaly.git
cd addaly

# 1. Install frontend packages
cd web
npm ci

# 2. Build the frontend once, so the Go server has files to serve
npm run build
cd ..

# 3. Run the server
cd server
ADMIN_PASSWORD=choose-a-password \
SESSION_SECRET=any-long-random-text-here \
HOST=127.0.0.1 PORT=8731 DATA_DIR=./data \
go run .
```

Open `http://localhost:8731`. Open it in two browser windows to chat with yourself.

While working on the frontend you can run `npm run dev` inside `web` for hot reload. The build step above writes the finished site into `server/web`, which is embedded into the Go binary.

---

## Build for production

```bash
# Frontend
cd web
npm ci
npm run build          # writes to ../server/web

# Server, a single static Linux binary
cd ../server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
go build -ldflags "-s -w -X main.version=1.0.0" -o addaly .
```

Always rebuild the frontend before building the binary, because the website files are embedded at build time. For an ARM server use `GOARCH=arm64`.

The result is one file named `addaly`.

---

## Deploy on a Linux server

Tested on Ubuntu. A small server is enough, since chats live in memory and each chat needs very little.

1. Build the binary as shown above, or download one you built earlier.
2. Put `addaly`, `install.sh` and `.env.example` in one folder on the server. Keep this layout, because the installer looks for the files next to itself:

   ```
   addaly/
   ├── addaly
   ├── install.sh
   └── .env.example
   ```

3. Run the installer as root:

   ```bash
   bash addaly/install.sh
   ```

The installer:
- creates a system user named `addaly`
- copies the binary to `/opt/addaly/`
- creates `/opt/addaly/.env` with a random admin password and secret on the first run, and prints the password once
- creates and starts a systemd service named `addaly`
- checks `/healthz` and tells you if the server started

By default Addaly listens on `127.0.0.1:8731`, which is only reachable from the same machine. Put a reverse proxy or a tunnel in front of it, as described next. Do not open the port to the internet directly.

Useful commands:

```bash
systemctl status addaly          # is it running
journalctl -u addaly -n 50       # recent logs
systemctl restart addaly         # after changing .env
curl http://127.0.0.1:8731/healthz
```

---

## Publish with Cloudflare Tunnel

A tunnel is the easiest way to publish the site. You need no open ports and you get HTTPS for free.

1. In Cloudflare Zero Trust, create a tunnel and install `cloudflared` on the server with the command shown.
2. Add a published route: choose a hostname you own, service type **HTTP**, URL `http://localhost:8731`.
3. Set `SITE_URL` in `/opt/addaly/.env` to that address, for example `https://chat.example.com`, then restart the service.

WebSocket works through the tunnel without any extra setting.

**Other options:** Nginx, Caddy or any reverse proxy also work. Pass the `Upgrade` and `Connection` headers so WebSocket connections go through, and forward the visitor address in `X-Forwarded-For`. Addaly trusts these headers only when the request comes from the same machine or a private network.

---

## Configuration

All settings are environment variables. The installer reads them from `/opt/addaly/.env`.

| Variable | Default | What it does |
| --- | --- | --- |
| `HOST` | `127.0.0.1` | Address to listen on |
| `PORT` | `8731` | Port to listen on |
| `DATA_DIR` | `./data` | Where settings and daily totals are stored |
| `ADMIN_PASSWORD` | none | Password for the admin panel. Choose a long one |
| `SESSION_SECRET` | random each start | Long random text used to sign cookies. Set it, otherwise admin logins and passes reset on every restart |
| `SITE_URL` | `http://localhost:8731` | Public address, used for page links, the sitemap, and to decide if cookies are Secure |
| `CONTACT_EMAIL` | empty | Shown on the contact page when set |
| `TIMEZONE` | `Asia/Dhaka` | Time zone for daily totals. Use any name such as `UTC` or `Europe/London` |
| `MAX_ONLINE` | `40000` | Most people allowed online at once |
| `MAX_CONN_PER_IP` | `6` | Most connections from one IP address |
| `ALLOWED_ORIGINS` | empty | Extra allowed origins for WebSocket, comma separated |
| `TURNSTILE_SITE_KEY` | empty | Cloudflare Turnstile site key |
| `TURNSTILE_SECRET` | empty | Cloudflare Turnstile secret key |
| `TURNSTILE_HOSTNAMES` | empty | Extra hostnames a Turnstile token may come from. The host of `SITE_URL` is always allowed |

Generate a good secret with:

```bash
head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 40
```

Never commit your real `.env` file. The `.gitignore` in this project already excludes it.

---

## Admin panel

Open `/admin` and sign in with `ADMIN_PASSWORD`. It has two tabs.

- **Dashboard:** people online now, chats today, blocked messages today, reports today, hourly peak chart, daily history, and server CPU and memory
- **Blocklist:** everything you can tune without restarting
  - **Who can chat:** worldwide, or Bangladesh only. The country comes from the `CF-IPCountry` header, so the country limit needs Cloudflare in front. To limit to another country, change the `"BD"` value in `server/hub.go`, `server/settings.go` and `web/src/pages/admin/Admin.tsx`
  - **Human check:** the Turnstile switch, see below
  - Blocked words and blocked links, with switches to block all links, phone numbers and email addresses, and to mask blocked words
  - **Auto pause after reports:** pauses a user for 15 minutes after reports from 3 different people

Changes apply immediately and are saved to `DATA_DIR`.

---

## Human check with Cloudflare Turnstile

The human check is **off by default**, so the site works with no setup. Turn it on when bots start to appear.

1. In the Cloudflare dashboard, open Turnstile and create a widget for your hostname.
2. Put the site key and secret in `.env` as `TURNSTILE_SITE_KEY` and `TURNSTILE_SECRET`.
3. Restart the service: `systemctl restart addaly`.
4. In the admin panel, open the Blocklist tab and turn on **Human check**.

How it behaves for visitors:
- A new visitor sees a short check page before the chat. Most people pass invisibly in about a second. If Cloudflare is unsure, a box appears to tap.
- After passing, a signed cookie is set for 7 days, so the check does not come back while chatting or pressing Next.
- If the check takes too long, the visitor sees a retry button.

The switch needs both the keys and the toggle. With the toggle off, no check runs even if keys are set.

---

## Updating

Build the new binary, then run the installer again with the new files:

```bash
bash addaly/install.sh
```

It is safe to run many times. It replaces the binary and restarts the service, and it keeps your `.env` and `data` folder. People who are chatting during the restart reconnect on their own within a few seconds.

---

## Privacy

- Messages exist only in memory while two people are connected. They are never written to disk.
- There are no accounts and no database.
- Only anonymous numbers are saved, such as the count of chats per day.
- IP addresses are used in memory for rate limits, connection limits and bans. Your reverse proxy or tunnel may keep its own logs, so check its settings and write your own privacy page to match what you really keep.
- The Privacy, Terms and Rules pages are in `web/src/pages/Doc.tsx`. Read them and edit them for your own site and your own country's rules.

---

## Customizing

| What | Where |
| --- | --- |
| Colors and themes | CSS variables at the top of `web/src/styles.css` |
| Site name and page texts | `web/src/pages/` and `web/index.html` |
| Footer text | `web/src/components/chrome.tsx` |
| Legal and rules pages | `web/src/pages/Doc.tsx` |
| Default blocked words and links | `defaultSettings()` in `server/settings.go` |
| Matching rules | `recentKeep` and `relaxAfter` in `server/hub.go` |
| How long a dropped chat is held | `defaultGrace` in `server/hub.go` |
| Icons, favicon, social image | `web/public/` |

After changing the frontend, run `npm run build` in `web`, then rebuild the binary.

---

## Testing

```bash
cd server
go vet ./...
go test -race ./...

cd ../web
npx tsc --noEmit
```

The Go tests cover the content filter, matching rules, rematch avoidance, session resume, the pass cookie and the human check switch.

---

## Troubleshooting

**The site does not open.** Check `systemctl status addaly` and `curl http://127.0.0.1:8731/healthz`. If healthz works, the problem is in the tunnel or proxy.

**Chats connect and drop at once.** Your proxy is not passing WebSocket. Allow the `Upgrade` and `Connection` headers.

**Admin login works, then logs out after a restart.** Set `SESSION_SECRET` in `.env`.

**The human check does not appear.** You need the two keys in `.env`, a restart, and the toggle turned on in the admin panel. Also make sure your hostname is added to the Turnstile widget.

**Region limit blocks everyone.** The limit reads `CF-IPCountry`. Without Cloudflare in front, switch the region setting back to worldwide.

**Everyone looks like the same IP.** Your proxy must run on the same machine or a private network, and it must send `X-Forwarded-For` or `CF-Connecting-IP`.

**Frontend changes do not show.** Rebuild the frontend first, then the binary. The website files are embedded at build time.

---

## License

MIT. See [LICENSE](LICENSE). You may use, change and publish this project freely.
