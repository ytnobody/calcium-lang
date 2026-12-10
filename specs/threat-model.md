# Calcium Threat Model

Status: Draft
Owners: calcium-lang maintainers
Related:

- `specs/secret-value-pipeline-spec.md` (Secret value and capability boundary)
- `specs/module-import-spec.md` (module resolution)
- `specs/module-registry-spec.md` (Boneyard registry identity and review process)

## Summary

This document is the repo-wide counterpart to `specs/secret-value-pipeline-spec.md`.
The Secret spec covers one specific boundary (Secret values crossing into
effects) and explicitly scopes out "protecting against all malicious code."
This document covers what happens *before* that boundary even matters: the
supply chain that decides what code runs at all (local files, project-local
modules, Boneyard-registry-resolved modules, direct GitHub-URL modules, the
global module cache), and the three network-facing or multi-tenant surfaces
built on top of the language (the playground HTTP server, the LSP, and the
VS Code extension).

It was written in response to a security re-scan (Coaspira Secure Seek,
`develop` @ `58521b1`, 2026-12-10) that found the attack surface was
enumerable from code and specs, but no document stated who the assumed
attacker is or where the defended boundary sits. See
[issue #218](https://github.com/ytnobody/calcium-lang/issues/218).

## Components

| Component | What it is | Where it runs |
|---|---|---|
| **Entry program** | The `.ca` file (or `.bone` bytecode) passed to `calcium run` / `calcium` | Local process, full privileges of the invoking OS user |
| **Project-local modules** | Files under `calcium_modules/<author>/<module>/` resolved relative to the entry file | Same process as the entry program |
| **Boneyard-registry-resolved remote modules** | Modules fetched via `author/module` import syntax, resolved through the Boneyard registry index and then downloaded from the author's GitHub repo | Downloaded over the network, cached locally, then run in the same process as the entry program |
| **Direct GitHub-URL remote modules** | Modules imported via a literal `"github.com/author/repo"` string, bypassing the registry index entirely | Same as above, but with no registry-level metadata or (in the registry's intended design) review step in front of them |
| **Global module cache** | `~/.calcium/cache/`, shared across all projects for the invoking OS user | Local filesystem, trusted implicitly once populated |
| **Playground HTTP server** (`cmd/playground-server`) | A Go HTTP server that serves the browser playground and/or executes submitted Calcium snippets | A host process, potentially internet-reachable if an operator deploys it publicly |
| **LSP** (`cmd/calcium-lsp`, `pkg/lsp`) | A stdio-based language server launched by an editor | Local process, same OS-user privileges as the editor, spawned per-workspace |
| **VS Code extension** (`vscode-calcium/`) | Client that launches the LSP and the `calcium` binary based on workspace settings | Runs inside VS Code's extension host, with the privileges of the editor process |

## Trust boundaries

```
 [ untrusted: remote code/data ]
        |
        |  (1) module resolution + fetch
        v
 [ Boneyard registry index ] --fetch--> [ author's GitHub repo ] --fetch--> [ global module cache ]
        ^                                                                        |
        |  (2) direct GitHub URL, no registry step                               |
 [ GitHub repo URL in source ] ------------------------------------------------>  |
                                                                                   v
 [ project-local modules ] ------------------------------------------------> [ Calcium VM process ]
                                                                                   ^
 [ entry program (trusted by definition: it's what the user chose to run) ] ------/

 [ editor / workspace settings ] --(3) launches with configured path--> [ calcium-lsp process ]

 [ browser / anonymous HTTP client ] --(4) untrusted network input--> [ playground-server ]
```

Boundary notes:

1. **Fetch boundary (registry → cache → VM):** Everything on the left of this
   boundary is attacker-reachable in principle (a malicious module author, or
   a compromised registry/distribution account). Everything that crosses it
   becomes code running with the invoking user's full OS privileges. There is
   no sandbox, capability restriction, or privilege drop between "module
   fetched" and "module executing." See "What this project does NOT defend
   against" below.
2. **Direct-GitHub-URL boundary:** Identical destination (the VM process) but
   skips the registry's intended index/author-identity/AI-review step
   entirely (see `specs/module-registry-spec.md`'s "AI Review" section,
   which is a registry-side control that a direct GitHub URL import never
   passes through). Integrity verification for this path is tracked in
   [#207](https://github.com/ytnobody/calcium-lang/issues/207).
3. **Workspace-trust boundary (editor → LSP/CLI path):** A workspace's
   `.vscode/settings.json` can set `calcium.lsp.path` (and similar settings)
   to an arbitrary executable path. Opening an untrusted repository in an
   editor with this extension installed can mean the editor silently runs
   whatever that setting points to. Tracked as
   [#210](https://github.com/ytnobody/calcium-lang/issues/210).
4. **Network boundary (anonymous client → playground-server):** Any HTTP
   client that can reach a deployed playground instance is, by default,
   untrusted. What the server does with submitted code/requests (execute
   it, how long, with what resource limits, at what rate) determines how
   much that boundary actually protects the host. Several sub-issues below
   address pieces of this (bind address, headers, rate limiting, timeouts).

## Attacker personas

- **Malicious module author.** Publishes a module (to Boneyard or a plain
  GitHub repo) that looks legitimate but contains harmful code, or publishes
  a benign module and later pushes a malicious update to the same ref.
- **Compromised or hijacked registry/distribution account.** An attacker who
  gains control of a previously-trusted author's GitHub account or the
  Boneyard registry repo itself, and uses that trust to distribute malicious
  code under an established module name.
- **Developer opening an untrusted repository in their editor.** Someone who
  clones or checks out a repository they don't fully trust (e.g. to review a
  PR) and opens it in an editor with the Calcium extension installed, before
  evaluating the repository's own workspace settings.
- **Anonymous user of a publicly-hosted playground instance.** Someone with
  only HTTP access to a deployed `playground-server`, no other foothold.
- **Another local user on a shared multi-user machine.** Someone who can
  read files, observe processes, or write to shared locations (e.g.
  world-readable history files, predictable temp paths) but does not control
  the Calcium process directly.

## STRIDE pass by component

Status legend: **Mitigated** (control exists and is believed adequate),
**Partial** (some control exists but gaps remain), **Open** (no control;
tracked as a known gap), **Out of scope** (see non-goals).

### Entry program / local modules

| Threat | Description | Status |
|---|---|---|
| Tampering | Malformed `.bone` bytecode crafted to corrupt VM state | Mitigated — `.bone` instructions are validated instead of trusted ([#204](https://github.com/ytnobody/calcium-lang/issues/204)) |
| Tampering | Unvalidated `NumLocals` / forged module identity in `.bone` files | Open ([#212](https://github.com/ytnobody/calcium-lang/issues/212)) |
| Denial of Service | Unbounded execution (infinite loop, unbounded allocation) | Open — no instruction-count or memory budget in the VM ([#211](https://github.com/ytnobody/calcium-lang/issues/211)) |
| Information Disclosure | REPL history file world-readable | Mitigated — created `0600` ([#213](https://github.com/ytnobody/calcium-lang/issues/213)) |
| Elevation of Privilege | Any code in the entry program or an imported module runs with the full OS privileges of the invoking user (file I/O, network, process spawn) | **Out of scope by design** — see non-goals |

### Module supply chain (registry, direct GitHub URL, global cache)

| Threat | Description | Status |
|---|---|---|
| Tampering | Remote module content modified in transit or at rest with no integrity check against a pinned hash/commit | Open — integrity verification is incomplete ([#207](https://github.com/ytnobody/calcium-lang/issues/207)) |
| Tampering | Fetch pinned to a mutable ref (branch) instead of a fixed commit when a lockfile exists | Mitigated — fetches pin to `calcium.lock`'s recorded commit when present ([#203](https://github.com/ytnobody/calcium-lang/issues/203)) |
| Tampering | Registry/module dependency graph with cycles or unbounded depth, enabling resource exhaustion during resolution | Open ([#208](https://github.com/ytnobody/calcium-lang/issues/208)) |
| Tampering | Malicious author/module name used for path traversal into the local filesystem (e.g. `calcium_modules/`, global cache) | Mitigated — author/name validated before use in filesystem paths ([#205](https://github.com/ytnobody/calcium-lang/issues/205)) |
| Tampering | Registry/module content fetched over plaintext HTTP, allowing on-path modification | Mitigated — plain HTTP fetches are refused ([#201](https://github.com/ytnobody/calcium-lang/issues/201)) |
| Elevation of Privilege | A module is granted the same ambient authority as the entry program (filesystem, network, process spawn) regardless of its declared purpose | Open — no capability/permission model scoped to individual modules ([#209](https://github.com/ytnobody/calcium-lang/issues/209)) |
| Information Disclosure | A spawned child process inherits the full parent environment, including unrelated secrets in env vars | Mitigated — child processes no longer inherit the environment by default |
| Information Disclosure | Known vulnerabilities in the Go standard library used to build the toolchain | Open — tracked as a dependency-hygiene issue ([#206](https://github.com/ytnobody/calcium-lang/issues/206)) |
| Repudiation / Spoofing | A module's declared `namespace` is used instead of its resolved module identity when evaluating runtime policy (e.g. the Secret-write allowlist) | Mitigated at the Secret boundary — canonical module IDs, not declared namespaces, are what policy checks (see `specs/secret-value-pipeline-spec.md`, "Module identity") |

### Playground HTTP server

| Threat | Description | Status |
|---|---|---|
| Tampering / Information Disclosure | Missing standard security response headers | Mitigated ([#199](https://github.com/ytnobody/calcium-lang/issues/199)) |
| Elevation of Privilege | Server bound to all interfaces by default, reachable beyond the intended audience | Mitigated — defaults to localhost-only bind; an operator must opt in to a wider bind ([#198](https://github.com/ytnobody/calcium-lang/issues/198)) |
| Tampering | Overly permissive Content-Security-Policy (`unsafe-inline`, CDN wildcard) weakens XSS mitigation | Open ([#214](https://github.com/ytnobody/calcium-lang/issues/214)) |
| Spoofing / Tampering | No HSTS header when served behind a TLS-terminating reverse proxy | Open ([#215](https://github.com/ytnobody/calcium-lang/issues/215)) |
| Tampering | CDN-hosted assets (e.g. CodeMirror) loaded without Subresource Integrity; release artifacts unsigned | Open ([#216](https://github.com/ytnobody/calcium-lang/issues/216)) |
| Denial of Service | No HTTP request timeout or rate limiting, allowing resource exhaustion by an anonymous client | Open ([#217](https://github.com/ytnobody/calcium-lang/issues/217)) |
| Denial of Service | Any Calcium code the server executes on behalf of a request inherits the VM's lack of an execution/memory budget | Open — same root cause as [#211](https://github.com/ytnobody/calcium-lang/issues/211), with higher impact here because the caller is anonymous and remote |

### LSP (stdio-based)

| Threat | Description | Status |
|---|---|---|
| Elevation of Privilege | The LSP process runs with the editor user's OS privileges and processes untrusted workspace content (source files, project config) | Out of scope by design — the LSP is a local developer tool, not a sandbox; this mirrors the entry-program trust model |
| Denial of Service | Malformed or adversarial source content causing excessive LSP-side resource use (parsing, diagnostics) | Open — not separately audited; inherits VM/parser-level gaps such as [#211](https://github.com/ytnobody/calcium-lang/issues/211) where diagnostics involve execution |

### VS Code extension

| Threat | Description | Status |
|---|---|---|
| Elevation of Privilege | `calcium.lsp.path` (and similar settings) is a workspace-level setting that can point at an arbitrary executable; opening an untrusted repository can cause the editor to launch attacker-chosen code | Open ([#210](https://github.com/ytnobody/calcium-lang/issues/210)) |
| Tampering | Extension launches the `calcium` CLI against workspace files without otherwise sandboxing what those files can cause the CLI to do (same supply-chain/module risks as the CLI itself) | Out of scope by design — see "Entry program" above; the extension does not add isolation beyond what the CLI provides |

## What this project does NOT defend against

Mirroring `specs/secret-value-pipeline-spec.md`'s own non-goals section, and
stated plainly per the scan's framing:

- **Importing an untrusted module is equivalent to running arbitrary code
  with your own OS privileges.** There is no sandbox, no capability
  restriction on filesystem/network/process access, and no privilege
  separation between the entry program and any module it imports — local,
  registry-resolved, or direct-URL. The Secret/capability pipeline
  (`specs/secret-value-pipeline-spec.md`) narrows *one* channel (Secret
  values reaching effects); it does not constrain anything else a module can
  do with its full ambient authority.
- **Side channels.** Timing attacks, memory inspection, and similar
  side-channel leakage are not addressed anywhere in the runtime.
- **A compromised host OS or compromised Go toolchain.** This document
  assumes the OS kernel, filesystem permissions, and the Go compiler/runtime
  are trustworthy; it does not defend against a attacker who already
  controls those layers.
- **Guaranteed integrity of registry metadata or author identity beyond
  GitHub's own account security.** Boneyard's registration/review flow
  (`specs/module-registry-spec.md`) raises the bar for casual abuse but does
  not prevent a determined attacker who compromises an author's GitHub
  account, nor does it apply at all to direct GitHub-URL imports.
- **Protection of a multi-user machine's other users from each other** beyond
  ordinary OS file permissions (e.g. the REPL history and cache files use
  conservative permissions, but the VM does not run as a separate OS user or
  in any additional isolation).
- **Resource-exhaustion protection by default.** Until the execution/memory
  budget work ([#211](https://github.com/ytnobody/calcium-lang/issues/211))
  lands, any code the VM runs — including code submitted to a playground
  instance — can consume unbounded CPU, memory, or time.
- **Availability guarantees for publicly deployed instances.** Operators who
  expose `playground-server` to the internet are responsible for the
  deployment's own availability posture (reverse proxy timeouts, rate
  limiting, capacity) beyond what the server-side mitigations above provide.

## Residual risk summary / recommended operator posture

- Prefer `calcium run --cached-only` when running code that imports modules
  you have not reviewed; this disables fetching new, unreviewed code over the
  network for that run (modules already in the local cache are still
  trusted, so this is not a substitute for reviewing what gets cached).
- Review a module's source before adding it as a dependency, the same as you
  would for any other language's third-party package. Registry membership in
  Boneyard is not a safety certification.
- Do not deploy `playground-server` to the public internet without applying
  the mitigations for its still-open issues above (rate limiting, request
  timeouts, HSTS/CSP hardening), and be aware that even with those in place
  it executes arbitrary submitted code with no resource budget.
- Treat opening an unfamiliar repository in an editor with the Calcium
  extension installed as equivalent to trusting that repository's workspace
  settings; review `.vscode/settings.json` before opening, or disable
  workspace-trust-sensitive settings, until [#210](https://github.com/ytnobody/calcium-lang/issues/210) is resolved.

## Maintenance

Any change that adds a new primitive, a new module-loading format, or a new
distribution path (e.g. a new way to fetch or resolve modules, a new network
surface) must update this document. See `CONTRIBUTING.md`.
