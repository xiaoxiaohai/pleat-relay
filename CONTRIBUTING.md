# Contributing to Pleat Relay

This repository covers host admission, the signaling tunnel, TURN credential issuance, the Compose deployment and the external relay probe. Changes to the native apps, hosted service or release channels belong with their maintainers. Document any wire-format or configuration change and how existing installations upgrade.

Use Go 1.23 or newer on Linux or macOS, with a C toolchain for the race detector. Run the following from the repository root.

```sh
go test -race ./...
go build ./...
sh -n init.sh
sh -n coturn-entrypoint.sh
python3 -m py_compile selfcheck.py
docker build -t routed:dev .
```

For deployment changes, check the rendered configuration with `docker compose config --quiet` using a local `.env`. For TURN behavior, include results from the [external relay probe](README.md#verify-the-relay-from-another-network), the two networks used and the transport tested. Keep generated secrets, certificates and backups off Git. CI scans tracked files for credential formats and private deployment files. A failed scan reports the affected file.

Open a focused pull request with the reason for the change, affected interfaces and exact checks run. Add a regression test for changes to enrollment, revocation or credentials. Use redacted examples. Submit security reports through the private channel in [SECURITY.md](SECURITY.md).
