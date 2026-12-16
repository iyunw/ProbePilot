# ProbePilot

**Distributed network and service probing for private infrastructure.**

[中文](README.md) · [Deployment](docs/deployment.md) · [Documentation](docs/README.md)

ProbePilot checks services from multiple network locations. Its topology view, source-to-target matrix and searchable history help investigate service failures, network path issues and disconnected agents.

The project is a development preview. Documentation is currently maintained in Chinese.

## Features

- ICMP, TCP, HTTP(S), PostgreSQL, Redis, MySQL, ClickHouse and MongoDB.
- HTTP methods, headers, bodies, status checks and response text assertions.
- Database read and write checks with expected state validation.
- Agent enrollment, task drafts and publishing, application acknowledgements.
- Persistent task cache, result replay, idempotent ingestion and concurrency limits.
- Historical queries, trends, cursor pagination and per-page CSV export.
- Webhook, Feishu, DingTalk, WeCom and Telegram notifications.
- Recovery, repeat reminders, grouping, maintenance windows and read-only accounts.

Repository: https://github.com/iyunw/ProbePilot

## Run from source

Requires Go 1.24+, Docker Engine and the Docker Compose plugin.

~~~bash
sh scripts/build-release.sh
cp deploy/.env.example deploy/.env
# Set POSTGRES_PASSWORD and ADMIN_PASSWORD in deploy/.env
cd deploy
docker compose up -d --build
~~~

The service binds to 0.0.0.0:8090 by default. Open http://SERVER_IP:8090 and allow TCP 8090 in the host firewall if needed. Use the actual server IP or hostname as the connection address. Enroll remote agents through a private network or VPN with an HTTPS endpoint.

See the [deployment guide](docs/deployment.md) for binaries, systemd, Docker and Kubernetes. Prebuilt official images and public release URLs are not available yet.

## Status and license

Single-server deployment only. Credentials are not encrypted at rest. Container and database verification limits are documented in the [acceptance report](docs/acceptance.md).

Licensed under the [MIT License](LICENSE). See [CONTRIBUTING](CONTRIBUTING.md) and [SECURITY](SECURITY.md) before submitting code or reports.
