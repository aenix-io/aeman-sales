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

## 4. Connectors and sequences

Everything in this section is optional: a connector that is not configured
hides its controls in the interface, and the MCP tools refuse with the setting
that is missing. Add the secrets to the same Secret as above; the chart reads
each key when it is present.

```sh
kubectl create secret generic aeman-sales \
  --from-literal=AEMAN_EXTENSION_SECRET=... \
  --from-literal=AEMAN_SALES_GIT_TOKEN=... \
  --from-literal=AEMAN_PIPEDRIVE_TOKEN=... \
  --from-literal=AEMAN_SALES_SECRET_KEY="$(openssl rand -hex 32)" \
  --from-literal=AEMAN_GOOGLE_CLIENT_ID=... \
  --from-literal=AEMAN_GOOGLE_CLIENT_SECRET=... \
  --from-literal=AEMAN_MAILREACH_KEY=... \
  --from-literal=AEMAN_APOLLO_KEY=... \
  --from-literal=AEMAN_PIPEDRIVE_WEBHOOK_USER=pipedrive \
  --from-literal=AEMAN_PIPEDRIVE_WEBHOOK_PASSWORD="$(openssl rand -hex 24)" \
  --dry-run=client -o yaml | kubectl apply -f -
helm upgrade aeman-sales ./charts/aeman-sales --reuse-values \
  --set publicURL=https://aeman.example.com
```

**Mailboxes (Gmail).** In the Google Cloud console of the Workspace, create an
OAuth client of type *Web application* in a project whose consent screen is
*Internal* (only the Workspace's own accounts may sign in, and Google does not
review the app). Enable the Gmail API, add the scopes `gmail.send`,
`gmail.readonly`, `openid` and `email`, and register the redirect URI
`https://<aeman>/api/x/sales/mailboxes/callback`. Its client id and secret are
`AEMAN_GOOGLE_CLIENT_ID` and `AEMAN_GOOGLE_CLIENT_SECRET`; `AEMAN_PUBLIC_URL`
is aeman's address, so the extension builds the same redirect URI. Without
`AEMAN_PUBLIC_URL` it reads the address from the forwarded request.

`AEMAN_SALES_SECRET_KEY` seals each mailbox's refresh token (AES-256-GCM)
before it is written to `mailboxes/<id>.yaml` in the data repository. Give 64
hex digits and keep the key: a new key cannot open the stored tokens, and each
mailbox then has to be signed in again. No token appears in clear text in the
repository, a response or a log.

**Warm-up (MailReach).** Create an email workspace in MailReach once, with the
Google service account that may act for the Workspace mailboxes, and note its
id. With `AEMAN_MAILREACH_KEY` (a project API key) and
`AEMAN_MAILREACH_WORKSPACE` (that id) set, a newly connected mailbox is
imported into the workspace for warm-up, pausing a mailbox pauses its warm-up, and the score is
read every hour. A mailbox sends only once its score reaches the floor in the
settings (70 by default).

**Enrichment.** `AEMAN_APOLLO_KEY` is an Apollo API key (a master key, since
the people search and the bulk match need one); Clay is optional: without
`AEMAN_CLAY_KEY` its controls are hidden. With a Clay API key in it (add
`--from-literal=AEMAN_CLAY_KEY=...` to the secret), the routines it runs are
named in the settings (`enrichment.clay_people_routine`,
`clay_company_routine`). The monthly credit
budget is `enrichment.monthly_credits` in the settings.

**Pipedrive webhooks.** Pipedrive calls the extension directly, not through
aeman, so `POST /hooks/pipedrive` has to be reachable from the internet (an
ingress path to the extension's service that exposes this one path only). In
Pipedrive, under *Tools and apps → Webhooks*, create a webhook for the event
`change.deal` (or `updated.deal` on v1) with the URL
`https://<public host>/hooks/pipedrive` and HTTP auth with
`AEMAN_PIPEDRIVE_WEBHOOK_USER` and `AEMAN_PIPEDRIVE_WEBHOOK_PASSWORD`. Without
the password the route answers 404.

**The sequences** run every five minutes (`AEMAN_SEQUENCE_INTERVAL`): they read
the replies, make the drafts and send what the owner approved. Nothing goes
out without approval, except an approved template's unedited fill on a step
marked `auto`, and never past a mailbox's daily cap.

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

`--dev-fake-connectors` stands fakes in for Apollo, Clay, Google, MailReach
and the mailboxes, so the Mailboxes screen, enrichment and the sequences can be
shown without an account anywhere; no email leaves the machine. It is refused
unless `--listen` is a loopback address. In this mode
`POST /api/x/sales/dev/reply` (`{"draft_id": …, "kind": "reply" | "negative"
| "bounce" | "out_of_office", "text": …}`) drops an answer to a sent draft into
its mailbox and runs the sequences, to show reply detection.
