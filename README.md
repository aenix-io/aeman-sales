# aeman-sales

Account-based outreach for [aeman](https://github.com/aenix-io/aeman): target
companies, the people in them, every touch we made with those people and every
reaction we got, the market signals that tell us when to speak, and the
hand-over to Pipedrive once a person has answered commercially.

aeman-sales is an aeman *extension*. It runs as a service of its own, and aeman
shows it as part of itself: at `/x/sales/` of aeman's address, under aeman's
sign-in and in aeman's header, with its MCP tools at `/mcp/x/sales`. The data
lives in a private git repository of its own, and whoever can read that
repository can read the module; whoever can push to it can change it.

[Русская версия](README.ru.md)

## What is inside

- `pkg/sales` is the pure domain: the touch → stage rules, quiet days, offer
  reasons, the daily batch, the Pipedrive hand-over rule, the Apollo import
  matcher, the progress and pipeline reports.
- `internal/store` keeps the clone of the data repository: one commit per
  write, pushed in the background, with a rejected push fetched and replayed.
- `internal/service`, `internal/api` and `internal/mcptools` provide the actions,
  the REST API under `/api/x/sales/` and the `sales_*` MCP tools.
- `internal/identity` verifies the identity aeman signs, and `internal/forge`
  asks the forge what the visitor may do with the data repository.
- `web/` is the React UI, built into the binary.

The design is in [docs/design/sales.md](docs/design/sales.md), and running it next
to aeman is described in [docs/deploy.md](docs/deploy.md).

## Quick start without aeman

```sh
git init --bare /tmp/sales-demo.git
make build
./aeman-sales serve --data-repo /tmp/sales-demo.git --data /tmp/sales-demo-clone --dev-login "$USER"
open http://127.0.0.1:8790/x/sales/
```

`--dev-login` skips aeman's identity and is refused unless the server listens
on a loopback address.

## Development

```sh
make test        # go test -race ./...
make lint        # golangci-lint v2.13.2
make test-web    # typecheck and vitest (TZ=UTC)
make build       # the UI, then the binary
```

## Container image

`ghcr.io/aenix-io/aeman-sales` is built for linux/amd64 and linux/arm64 on every
`v*` tag (`.github/workflows/release.yml`). GitHub creates a new package as
private, and its API cannot change that, so the package's visibility is switched
to public once by hand after the first push (package settings → Change
visibility).

A Helm chart is in `charts/aeman-sales`.

## License

Apache License 2.0, see [LICENSE](LICENSE).
