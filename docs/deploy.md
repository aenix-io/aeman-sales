# Running aeman-sales next to aeman

aeman-sales is an aeman extension: a separate service that aeman shows as part
of itself, at aeman's address, under aeman's sign-in and in aeman's header. The
browser never talks to the extension directly: aeman proxies its paths and signs
every forwarded request with the visitor's identity. This page sets up the
three pieces this needs: the private data repository, the extension itself, and
the four settings on aeman's side.

## 1. The data repository

Create an empty private repository on the forge aeman signs in with, for
example `github.com/your-org/sales-data`. Who may see the sales module is
decided by this repository alone: a person who can read it reads the module,
a person who can push to it may also change it. Give your sales team access to
the repository, and nobody else.

The extension pushes with a credential of its own, `AEMAN_SALES_GIT_TOKEN`: on
GitHub a fine-grained token with *Contents: read and write* on this one
repository (or a classic token with `repo`), on GitLab a project access token
with `write_repository`. On the first start the extension initialises the empty
repository with `sales.yaml` holding the default settings.

## 2. The extension

Pick a shared secret, for example `openssl rand -hex 32`. aeman and the
extension both hold it; it is the key of the HMAC that signs the identity.

The container image is `ghcr.io/aenix-io/aeman-sales`. It listens on
`0.0.0.0:8080` and keeps the clone under `/data`, so mount a volume there:

```sh
docker run -d --name aeman-sales \
  -v aeman-sales-data:/data \
  -e AEMAN_SALES_REPO=https://github.com/your-org/sales-data.git \
  -e AEMAN_SALES_GIT_TOKEN=... \
  -e AEMAN_EXTENSION_SECRET=... \
  -e AEMAN_TZ=Europe/Prague \
  ghcr.io/aenix-io/aeman-sales:latest
```

In Kubernetes, the chart in `charts/aeman-sales` runs one replica (one clone,
one writer) with a volume claim for the clone and reads the secrets from an
existing Secret:

```sh
kubectl create secret generic aeman-sales \
  --from-literal=AEMAN_EXTENSION_SECRET=... \
  --from-literal=AEMAN_SALES_GIT_TOKEN=... \
  --from-literal=AEMAN_PIPEDRIVE_TOKEN=...
helm install aeman-sales ./charts/aeman-sales \
  --set dataRepo=https://github.com/your-org/sales-data.git \
  --set timezone=Europe/Prague \
  --set pipedrive.domain=your-company
```

Keep the extension's port reachable from aeman only (a ClusterIP service, a
private network): aeman is the one that signs visitors in.

The full list of settings is in `.env.example` and in `docs/design/sales.md`
(Configuration). Pipedrive is optional: without `AEMAN_PIPEDRIVE_TOKEN` and
`AEMAN_PIPEDRIVE_DOMAIN` the module works without the hand-over and the
pipeline tab, and `AEMAN_PIPEDRIVE_READONLY=1` reads the real account while
refusing the hand-over (for a demo or a staging server).

## 3. aeman

Four settings on aeman's side register the extension:

```sh
# name=url: where aeman reaches the extension. The name must be sales.
AEMAN_EXTENSIONS=sales=http://aeman-sales:8080
# The same secret the extension holds.
AEMAN_EXTENSION_SECRET=...
# Forward the visitor's forge token to sales: it decides access by the
# visitor's own rights on the data repository.
AEMAN_EXTENSION_TOKENS=sales
# Optional: a short host name that redirects to /x/sales/ on aeman's address.
AEMAN_EXTENSION_HOSTS=sales.aeman.example.com=sales
```

aeman reads `/.well-known/aeman-extension` from the extension at start and
every five minutes, and asks `/api/x/sales/access` per visitor (cached for two
minutes) to decide whether to draw the "Sales" link in the board's header. The
module then lives at `https://<aeman>/x/sales/`, and its MCP tools at
`https://<aeman>/mcp/x/sales` behind aeman's OAuth.

aeman signs in with GitHub (or GitLab) with the `repo` scope, so the token it
forwards can see private repositories; a visitor whose sign-in predates that
scope signs in again.

## A local demo without aeman

`--dev-login <login>` skips the identity and grants that login read and write.
It is refused unless `--listen` is a loopback address. A bare local repository
is enough as the data repository:

```sh
git init --bare /tmp/sales-demo.git
make build
./aeman-sales serve --listen 127.0.0.1:8790 \
  --data-repo /tmp/sales-demo.git --data /tmp/sales-demo-clone --dev-login "$USER"
open http://127.0.0.1:8790/x/sales/
```

The "Board" link in the header goes to `/`, which outside aeman is the
extension's own redirect back to `/x/sales/`.
