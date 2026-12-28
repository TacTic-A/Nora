<p align="center">
  <a href="https://github.com/TacTic-A/Nora" target="_blank" rel="noopener noreferrer">
    <img width="160" height="160" src="./dashboard/src/assets/logo.svg" alt="Nora logo">
  </a>
</p>

<h1 align="center">Nora</h1>

<p align="center">
  Unified GUI Censorship Resistant Solution Powered by <a href="https://github.com/XTLS/Xray-core">Xray</a>
</p>

<p align="center">
  <a href="https://github.com/TacTic-A/Nora/actions/workflows/build-dev.yml"><img src="https://img.shields.io/github/actions/workflow/status/TacTic-A/Nora/build-dev.yml?branch=dev&label=build&style=flat-square" alt="Build status"></a>
  <a href="https://github.com/TacTic-A/Nora/actions/workflows/binary-build.yml"><img src="https://img.shields.io/github/actions/workflow/status/TacTic-A/Nora/binary-build.yml?branch=dev&label=binary%20build&style=flat-square" alt="Binary Build status"></a>
  <a href="https://github.com/TacTic-A/Nora/actions/workflows/test-db.yml"><img src="https://img.shields.io/github/actions/workflow/status/TacTic-A/Nora/test-db.yml?branch=master&label=tests&style=flat-square" alt="Database Tests status"></a>
  <a href="https://github.com/TacTic-A/Nora/releases/latest"><img src="https://img.shields.io/github/v/release/TacTic-A/Nora?style=flat-square" alt="Latest Release"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/github/license/TacTic-A/Nora?style=flat-square" alt="License"></a>
</p>

## Overview

Nora is a proxy and VPN management platform for multi-user, multi-node deployments. Powered by Xray-core, it pairs a compiled Go gateway service with a modern React dashboard and a full REST API for managing proxy configurations, user quotas, subscriptions, and remote edge nodes.

See [per-node management connections](docs/node-control-transport.md) ([فارسی](docs/node-control-transport.fa.md)) for node-initiated connections and proxy settings.

## Features

- **Protocol Support**: VLESS, VMess, Trojan, Shadowsocks, Hysteria 2, WireGuard, AmneziaWG, and more.
- **Port Sharing & Fallbacks**: Run multiple protocols, users, and inbounds behind TLS, REALITY, or HAProxy.
- **Multi-Node Architecture**: Distribute traffic across remote edge servers with direct or node-initiated control connections and HTTP/SOCKS5 proxy support.
- **Subscription Engine**: Automatic subscription feeds for V2Ray/Xray (flat & legacy JSON), Clash, Clash Meta / Mihomo, Sing-box, Happ, Incy, Outline, raw links, and QR codes.
- **Composite Hosts & Per-Host Templates**: Client-side Xray load balancing, monitoring, failover, and custom per-host Xray JSON templates.
- **Traffic & Expiry Controls**: Total and periodic quotas (daily, weekly, monthly, yearly), speed limits, IP limits, next plans, and expiration dates.
- **Administrative Access**: Multi-admin roles with per-service limits, granular permissions, `created_traffic` accounting, and API keys.
- **Complete REST API**: OpenAPI/Swagger documentation for automation and external integrations.

## Prerequisites

- **Operating System**: Ubuntu 20.04+, Debian 11+, CentOS / RHEL 8+, AlmaLinux, or Rocky Linux
- **Architecture**: `amd64` (`x86_64`) or `arm64` (`aarch64`)
- **Privileges**: Root access (`sudo`)

## Installation

Nora runs natively as a compiled binary managed by `systemd`, with built-in database setup and update commands.

### Interactive Install

Choose your database backend interactively from the installer menu:

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora-binary.sh | sudo bash -s -- install
```

### Install with a Specific Database

Pass `--database` directly to skip the database selection menu:

#### MariaDB (Recommended for production)

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora-binary.sh | sudo bash -s -- install --database mariadb
```

#### MySQL

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora-binary.sh | sudo bash -s -- install --database mysql
```

#### SQLite (Lightweight / single-file)

```bash
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora-binary.sh | sudo bash -s -- install --database sqlite
```

### Install a Specific Version or Dev Build

```bash
# Specific release tag (combine with --database if needed)
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora-binary.sh | sudo bash -s -- install --version v1.3.0

# Latest development build
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/dev/scripts/nora/nora-binary.sh | sudo bash -s -- install --dev
```

## Database Configuration

| Engine | Best For | Default Location / Connection |
| --- | --- | --- |
| **MariaDB** | Production & high concurrency (Recommended) | Local MariaDB service with generated credentials |
| **MySQL** | Alternative relational deployment | Local MySQL service (with optional phpMyAdmin prompt) |
| **SQLite** | Small setups & low-resource servers | `/var/lib/nora/db.sqlite3` |

### Manual Configuration via `.env`

The database URL is configured in `/opt/nora/.env` (or `$APP_DIR/.env`) via `SQLALCHEMY_DATABASE_URL`:

```env
# SQLite
SQLALCHEMY_DATABASE_URL="sqlite:////var/lib/nora/db.sqlite3"

# MySQL or MariaDB
SQLALCHEMY_DATABASE_URL="mysql+pymysql://nora:YOUR_PASSWORD@127.0.0.1:3306/nora"
```

After changing database settings, apply migrations and restart Nora:

```bash
nora migrate
nora restart
```

## Service Management & CLI

Once installed, manage Nora using the global `nora` command:

```bash
# Service Control
nora up                 # Start service
nora down               # Stop service
nora restart            # Restart service
nora status             # Check service status
nora logs               # Follow real-time logs

# Updates
nora update             # Update to the latest stable release
nora update --dev       # Update to the latest development build
nora update --version v1.3.0  # Pin to a specific release

# Administration & Maintenance
nora cli                # Launch interactive CLI
nora cli admin create   # Create a new administrator account
nora migrate            # Apply database migrations
nora backup             # Create a manual backup (.nrbackup)
nora ssl                # Issue or renew SSL certificates
nora edit-env           # Edit environment file
nora help               # Show all available commands
```

## Multi-Node Setup

Install **Nora Node** on each remote server using the installer script:

```bash
# Stable release
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/master/scripts/nora/nora-node-binary.sh | sudo bash -s -- install

# Development build
curl -sL https://raw.githubusercontent.com/TacTic-A/Nora/dev/scripts/nora/nora-node-binary.sh | sudo bash -s -- install --dev
```

To run a second node on the same server, add `--name nora-node2`.

After installation, connect the node from the **Nodes** section in the Nora dashboard. See [Nora-node](https://github.com/TacTic-A/Nora-node) and the [node control transport guide](docs/node-control-transport.md) ([فارسی](docs/node-control-transport.fa.md)) for details.

## REST API Documentation

Once Nora is running, the interactive API docs are served from your configured panel URL and port:

- **Swagger UI**: `https://YOUR_DOMAIN_OR_IP:<PORT>/api/docs`
- **OpenAPI Spec**: `https://YOUR_DOMAIN_OR_IP:<PORT>/api/openapi.json`

Create API keys from the dashboard under **My Account -> API Keys**.

## License

This project is licensed under the GPL-3.0 License. See [LICENSE](./LICENSE) for details.
