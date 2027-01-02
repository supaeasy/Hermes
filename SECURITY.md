# Security

Hermes requires an account for everything except the sign-in page and the health check.
[Authentication and accounts](docs/AUTHENTICATION.md) describes setup, sessions, HTTPS and access from the internet.

- **Accounts:** administrators and readers. Readers see all comics and change only their own progress, favourites, preferences and password.
- **Passwords:** Argon2id with a random salt. Ten attempts a minute per address.
- **Sessions:** random tokens of which the server stores only a digest. They end after 24 hours without use or after seven days. Changes need the configured origin and a CSRF token.
- **Files:** Hermes reads only inside `HERMES_ALLOWED_ROOTS`, never follows links out of them and bounds the size of archives, pages and images. It changes comics only when an administrator deletes a file or turns on [organizing](docs/ORGANIZING.md).
- **Login for Metron:** encrypted with a key outside the database.

Never expose plain HTTP to the internet, and back up the database before an upgrade.

Found a vulnerability? Open an issue that says so, without how to use it.
