---
title: "Installation and first setup"
weight: -1
description: "Install the Nora panel with the binary or Docker installer, choose a database, create the first admin, set up SSL, and update, back up or uninstall."
---

Nora installs two ways: **binary** and **Docker**. With the binary install the panel runs as a systemd service on the server itself, and the database (MySQL or MariaDB) is installed on the same host. With Docker the panel runs in a container, and MySQL or MariaDB gets its own container too. Both are installed by one script, and afterwards the `nora` command is available on the server; run it with no arguments to open the interactive menu (TUI).

{{< panel-shot "install-tui-menu" "The interactive nora menu: panel status and the install and update section" >}}

1. **Status** — version, service state, install mode (binary or Docker), Xray state and uptime.
2. **Install and update** — the same actions this page runs as commands: `install`, `update` and `uninstall`. Arrow keys move, Enter selects and `q` exits; numbers and command names work too.

## Requirements

- A Linux server with **root** access; the installer refuses to run without it.
- Supported systems: Ubuntu and Debian (apt), CentOS and AlmaLinux (yum), Fedora (dnf), Arch (pacman) and openSUSE (zypper). The script installs `curl` and `jq` itself if they are missing.
- Binary builds are published for `amd64`, `arm64`, `386`, `armv5`, `armv6`, `armv7`, `ppc64le` and `s390x`; on anything else the script suggests the Docker install.
- A domain pointing at the server. The dashboard is not reachable by IP address, so you need a domain and an SSL certificate to sign in (explained below).
- The dashboard port defaults to **8000** and can be changed during the binary install; open whichever port you choose in the firewall. Port **80** must also be free to issue a domain certificate.

## Binary install (recommended)

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora-binary.sh | sudo bash -s -- install
```

Always pipe the script into `sudo bash -s --` exactly like this; the `sudo bash -c "$(curl ...)"` form can fail with `Argument list too long`.

For the dev channel:

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/dev/scripts/nora/nora-binary.sh | sudo bash -s -- install --dev
```

The script asks, in order:

1. **Database** — a menu with MySQL (recommended), SQLite and MariaDB. Pick with the arrow keys and Enter.

{{< panel-shot "install-tui-database" "Database choice in the binary installer: MySQL, SQLite and MariaDB" >}}

1. **Database** — MySQL and MariaDB are installed on the host and listen only on `127.0.0.1`. You can set the database password yourself (at least 12 characters with upper and lower case, a digit and a symbol) or leave it empty to generate a secure one; it is stored in the `.env` file.

2. **phpMyAdmin** — with MySQL or MariaDB the script offers to install phpMyAdmin and asks for its path (default `phpmyadmin`).
3. **Release channel** — `latest` (stable) or `dev` (the latest successful build of the dev branch). `--dev` or `--version` skips this question.
4. **Dashboard port** — 8000 by default; if the port is taken, the script asks for another.
5. **Initial admin** — the script offers to create a full-access admin right away; the username defaults to `admin` and the password is asked twice.
6. **SSL** — finally it offers to set up an SSL certificate now (see the SSL section below).

When it finishes, the service starts and logs are shown; press Ctrl+C to leave the log view — the panel keeps running in the background.

## Docker install

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora.sh | sudo bash -s -- install
```

If Docker is missing, the script installs it with Docker's official installer. The Docker install defaults to **SQLite**; pass `--database` for MySQL or MariaDB so the database container is created as well:

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora.sh | sudo bash -s -- install --database mariadb
```

Note that the update and restart buttons inside the panel only work on binary installs; with Docker you update and restart through the `nora` command.

## Install options

| Option | What it does |
| --- | --- |
| `--database sqlite\|mysql\|mariadb` | Choose the database without the prompt. The binary install asks interactively by default (MySQL when non-interactive); Docker defaults to SQLite. |
| `--dev` | Install the dev channel instead of the latest stable release. |
| `--version vX.Y.Z` | Install a specific release, for example `v0.5.2`. Cannot be combined with `--dev`. |

If Nora is already installed, the script asks before overwriting. Each script only manages its own mode: the binary script will not manage a Docker install and vice versa, and it tells you which script to use if you pick the wrong one.

## After installing: first sign-in

- The application lives in `/opt/nora`, its settings in `/opt/nora/.env`, and its data in `/var/lib/nora`. Certificates are kept in `/var/lib/nora/certs`.
- If you did not create an admin during install, create one now:

```bash
nora cli admin create --role full_access
```

Full-access admins can only be created with the on-box CLI or by another full-access admin. To promote an existing admin:

```bash
nora cli admin change-role --username NAME --role full_access
```

- The dashboard is not reachable by IP address. Point a domain at the server, get a certificate, then open `https://YOUR_DOMAIN:8000/dashboard/` (use your chosen port if you changed it).
- Without a domain, for testing only, open an SSH tunnel and use `http://localhost:8000/dashboard/` while it is open:

```bash
ssh -L 8000:localhost:8000 user@server
```

## SSL certificates

The installer offers SSL setup at the end; you can also do it any time later:

```bash
nora ssl issue --email you@example.com --domains panel.example.com
```

There are three kinds of certificate:

| Kind | When to use it |
| --- | --- |
| Domain certificate (Let's Encrypt) | The normal case; the domain must point at the server and port 80 must be free. Separate several domains with commas. |
| Temporary public IP certificate (Let's Encrypt) | When you have no domain; it is short-lived (about 6 days). Request it with `--ip-address 203.0.113.10`. |
| Self-signed IP certificate | A local fallback; the browser shows a warning. Request it with `--provider self-signed`. |

IP addresses and domains cannot be mixed in one request. To renew:

```bash
nora ssl renew --domain panel.example.com
```

Without `--domain`, the domain is read from the `.env` file.

## Day-to-day commands

Every command starts with `nora`, and running it with no arguments opens the interactive menu. `nora help` shows the full list.

| Command | What it does |
| --- | --- |
| `nora status` | Panel and service status |
| `nora up` / `nora down` / `nora restart` | Start, stop and restart the services |
| `nora logs` | Show logs |
| `nora cli` | The panel CLI (admin management and more) |
| `nora migrate` | Run database migrations |
| `nora edit-env` | Edit the `.env` file |
| `nora edit` | Edit `docker-compose.yml` (Docker installs only) |
| `nora script-update` | Update the `nora` script itself |

## Updating

```bash
nora update
```

With no options it updates the channel you installed. `nora update --dev` switches to the dev channel and `nora update --version vX.Y.Z` installs a specific release. Back up first; database migrations cannot be rolled back.

## Backups

Take a manual backup with one command:

```bash
nora backup
```

For automatic backups to Telegram, configure the backup service; it asks for a bot token and chat ID and creates a cron job (daily at midnight, or every 1–24 hours):

```bash
nora backup-service
```

The same command reconfigures or removes the backup service. You can also back up and restore from the dashboard itself; see the dashboard page for details.

## Uninstalling

```bash
nora uninstall
```

It asks for confirmation, stops the services, removes the script and the application files (`/opt/nora`), and on Docker installs removes the images too. Finally it asks separately whether the data (`/var/lib/nora`) should also be deleted; keep it and a later install picks up where you left off.

## Quick troubleshooting

- **The dashboard does not open:** it never opens by IP; use a domain with a certificate, or an SSH tunnel for testing. Check `nora status` and `nora logs`.
- **The dashboard port is taken:** choose another port during install, or change `UVICORN_PORT` in `/opt/nora/.env` and run `nora restart`.
- **The certificate will not issue:** the domain's DNS must point at this server and port 80 must be free; then run `nora ssl issue` again.
- **The script complains about the install mode:** manage a binary install with the binary script and a Docker install with the Docker script.
