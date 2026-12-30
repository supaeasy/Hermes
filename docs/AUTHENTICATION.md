# Authentication and accounts — v0.6.0 implementation

The library server requires an account for every private API, including pages,
covers, artwork and metadata. Library content and shared editorial data belong to
the installation; reading progress and preferences belong to each account.

## Local setup and recovery

Stop the library server first. Create a consistent backup of the database before
upgrading (stop all writers; include the SQLite WAL if it has not been checkpointed).
Do not copy a changing database file as a backup. Keep the backup outside the
application's working database location.

Build the local administrator utility from `backend`:

```text
go build -o hermes-admin ./cmd/admin
```

On Windows use `hermes-admin.exe` as the output name. The command takes exactly
`setup <database-file>` or `recover <database-file>`. It acquires the same ownership
lock as the library server and reads a JSON object with `username` and `password`
from standard input. The database parent directory must already exist. Never put
passwords in command arguments, shell history, checked-in files or logs.

For example, with Python already installed, use its hidden password prompt and
pipe directly to the utility (replace the database argument with your local path):

```sh
python3 -c 'import getpass,json,sys; print("Username: ",end="",file=sys.stderr,flush=True); u=sys.stdin.readline().strip(); p=getpass.getpass("Password: "); print(json.dumps({"username":u,"password":p}))' | ./hermes-admin setup ./data/hermes.db
```

On PowerShell, use hidden password input without a credential file:

```powershell
$accountName = Read-Host 'Username'
$accountSecret = Read-Host 'Password' -AsSecureString
$secretPointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($accountSecret)
try {
    $accountPlain = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($secretPointer)
    @{ username = $accountName; password = $accountPlain } |
        ConvertTo-Json -Compress |
        .\hermes-admin.exe setup .\data\hermes.db
} finally {
    [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($secretPointer)
    $accountPlain = $null
    $accountSecret.Dispose()
}
```

Usernames contain 3–64 ASCII letters, digits, dots, underscores or hyphens, start
with a letter/digit, and are unique without regard to case. Passwords accept
12–1024 UTF-8 bytes. Setup creates one administrator and copies legacy reading
progress, including completion and timestamps, in one transaction. The original
`reading_progress` table remains intact. Setup cannot be repeated after completion.
Other accounts begin with no progress. The browser displays setup instructions
until the local command completes; there is no public account-claim endpoint.

Recovery uses the same input procedure with `recover` instead of `setup`. It resets
and re-enables an existing administrator and revokes that account's sessions. It
does not reopen bootstrap, delete accounts, or modify reading progress.

## Server configuration

Set `HERMES_PUBLIC_ORIGIN` to the exact browser origin, including scheme and any
non-default port, without a path. Separate several HTTPS addresses with commas; every
address has its own sign-in. Production mode requires HTTPS. Terminate TLS
at your independently configured reverse proxy and expose frontend and `/api`
under that same origin. Standalone builds compiled with the hermes_web build tag serve the
embedded production frontend and API from the same executable.
Hermes does not terminate TLS itself. With an HTTPS origin it reads the address of
the browser from the last entry in `X-Forwarded-For`, which your proxy must add, and
only from connections out of a private network. Sign-in attempts count per address
(per /64 network with IPv6). Refused attempts are logged with their address; names
without an account are not logged, because they may be passwords.

### Reachable from the internet

Set `HERMES_ADMIN_HOME_ONLY=1` to give administrators their rights only in the home
network, which includes Tailscale. From elsewhere their sign-in is refused like a
wrong password, and a session started at home can only read. If the proxy does not
send `X-Forwarded-For`, this applies at home too. A home network that opens Hermes
over its public IPv6 address also counts as elsewhere. Create a reader account for
use on the road. Expose only the HTTPS port of the proxy, never the port of Hermes.

### Shared with guests over Tailscale

Run Tailscale in a container of its own that serves only Hermes, and share that device.
Guests then reach nothing else on your server. The
[Docker repository](https://github.com/supaeasy/hermes-docker#sharing-over-tailscale)
has a ready example. Add the address of the device to `HERMES_PUBLIC_ORIGIN` and create
a reader account for every guest. With `HERMES_ADMIN_HOME_ONLY=1`, visitors through
Tailscale Serve count as elsewhere, so administrators cannot sign in there.

For local development only:

```powershell
$env:HERMES_PUBLIC_ORIGIN = 'http://127.0.0.1:5173'
$env:HERMES_DEV_HTTP = '1'
$env:HERMES_ADDR = '127.0.0.1:8099'
```

Open that exact origin; `localhost` and `127.0.0.1` are different origins.
Development HTTP mode permits only loopback origins and the main executable
rejects a non-loopback listener. Vite's existing `/api` proxy remains supported.
Without an explicit origin the secure default is `https://localhost`; set the
actual origin before using a different host. Invalid authentication configuration
fails closed. The legacy `cmd/server` archive utility binds only to loopback and
is not a supported production server; do not reverse-proxy it.

Configure the frontend host/proxy to disable caching for `/api`, prohibit framing
(`frame-ancestors 'none'`), and serve a Content Security Policy compatible with
local scripts and styles. A production starting point is `default-src 'self';
script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:;
connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'`.
Vite development needs its own websocket allowances. Validate proxy behavior
before exposing Hermes through a reverse proxy.

## Session and permission behavior

- Argon2id: 19 MiB, two iterations, one lane, random salt; at most one password
  hash runs concurrently. No passwords, hashes or session tokens are logged.
- Opaque sessions expire after 24 hours idle or seven days absolute. Database
  activity updates are coalesced to five minutes. At most 20 sessions per account
  are retained; issuing a new session removes expired and excess old sessions.
- HTTPS uses a host-only `__Host-hermes` cookie with Secure, HttpOnly, Path `/`,
  SameSite Strict. Explicit local HTTP mode uses a separate `hermes_dev` cookie.
- Mutations require the configured Origin and a session-bound CSRF header.
  Login requires the Origin and JSON. Login and password verification are limited
  to ten attempts per minute per directly connected IP; a global hash limit also
  bounds resource usage. CSRF and session secrets are not placed in local storage.
- Readers browse shared content and change their own progress/preferences/password.
  Administrators manage accounts, library paths/scans, metadata, artwork, shared
  reading orders and global cover jobs. Root paths are omitted from reader library
  responses. The last active administrator cannot be disabled or demoted.
- Password and administrator account changes revoke sessions. Account disabling
  preserves progress. Users can sign out the current browser or all their devices.

## Browser privacy and appearance

Login starts with a traditional Hermes black/gold screen and supports all existing
themes. Account preferences are loaded before the library mounts. Logout and account
changes reset the page and cancel requests; other open tabs are notified. Deferred
reader progress is tied to the session that queued it. Navigation stays mounted
when entering/leaving the reader within the same account.

Existing browser preferences are not silently assigned to every new account. The
My Account settings page offers an explicit import of this browser's prior theme, reader and
universe preferences into the signed-in account.

The remembered cover wall is enabled by default after successful login, unless
disabled on this browser. The login screen and My Account explain the privacy
tradeoff and provide disable/forget controls. It copies up to 48 small JPEG thumbnails from already cached covers into
browser storage. It never alters source images or requests generation just for
decoration. These remembered images are intentionally visible after logout to
anyone using the browser. No titles, file paths or API URLs are saved with them.
Use Disable and forget to remove them and prevent automatic regeneration. Disable
the option on shared/public devices. My Account can explicitly re-enable it.
Logged-out decoration uses only local data images, with pause, reduced-motion and
hidden-tab support. Missing storage or cached covers falls back to the static screen.

My Account replaces the former account panel. The sidebar shows the current user's
avatar and username, links to My Account, and provides a separate sign-out control.
Administrators have a separate Administration settings tab for user management.
Profile pictures accept PNG/JPEG only, at most 2 MiB, 2048 pixels on each side and
4 million pixels total. The server validates and decodes the image with bounded
concurrency, then stores a metadata-free 256×256 JPEG in the account database.
Uploads and removal require CSRF verification; avatar reads are authenticated,
account-scoped and non-cacheable. Missing or removed pictures display initials.

## Upgrade and validation boundaries

Account tables are additive and initialized at database startup. Legacy CLI/database
helpers still read the legacy progress table; HTTP handlers use explicitly scoped
account queries. Downgrading to v0.5.0 does not expose new account progress to the
old server. Restore the pre-upgrade backup for a true rollback; retain the upgraded
database separately if newer progress must later be recovered. No automatic merge,
destructive down-migration, archive conversion or deployment is performed.

Before release, manually verify login/logout, account switching across tabs,
administrator controls, reader modes, all themes, mobile layouts and remembered
background disable/forget behavior in a real browser. The owner confirmed the prior
login/logout, background, account and progress flows; the final avatar/settings and
denser-mosaic changes still need a manual visual check. Reproduce the reader performance
methodology in PERFORMANCE.md before claiming equivalence on NAS hardware.

## Explicit private-network HTTP mode

HTTPS remains the default. Trusted private installations may opt in
using HERMES_PRIVATE_HTTP=1 with an explicit HTTP IP-address origin.

Example:

    HERMES_PRIVATE_HTTP=1
    HERMES_PUBLIC_ORIGIN=http://192.168.2.19:8100
    HERMES_ADDR=0.0.0.0:8100

Additional exact origins can be supplied through HERMES_HTTP_ORIGINS
as a comma-separated list of private IP-address origins, including
the installation's Tailscale address.

Direct peer addresses and Host headers are checked. Public IP addresses
are rejected. Forwarded headers do not override these checks.

Private HTTP uses a separate HttpOnly, SameSite Strict cookie.
Password authentication, exact-origin CSRF validation, authorization,
session expiration and rate limiting remain active.

Plain LAN HTTP does not encrypt credentials or session cookies.
Use trusted networks and firewall restrictions. Never expose this mode
through public port forwarding. Tailscale provides encrypted transport.

Production web builds use the hermes_web build tag with the compiled
frontend copied into backend/cmd/library/webdist before compilation.
Backend-only builds continue to support the separate development frontend.


## Production deployment validation

The standalone v0.6.0 release candidate was deployed on a Linux x86-64 NAS.
Backend health, embedded frontend delivery and Content Security Policy
headers were verified.

The embedded frontend does not require Node.js or Vite at runtime.
The local administrator utility is still required for initial setup
and account recovery.

Keep consistent database backups and preserve the integration encryption
key separately when encrypted Metron credentials are configured.

Plain private-network HTTP remains an explicit opt-in.
HTTPS is recommended, and public port forwarding of plain HTTP
is not supported.
