---
name: typespec-pattern
description: Conventions for writing the TypeSpec API contract in packages/openapi/src for this Connect RPC project — feature folders with main.tsp (routes) and model.tsp (models), POST-only operations, `/<package>.<Feature>Service/<Feature><Op>` route paths, and the Id/Base/CreateRequest/UpdateRequest model naming. Use whenever adding or changing an endpoint, RPC, interface, operation, request/response model, or feature folder under packages/openapi/src, even if the user only says "add an API for X", "expose a list endpoint", or "add a field to the request".
---

# TypeSpec Pattern (`packages/openapi/src/`)

The TypeSpec in `packages/openapi/src/` is the source of the API contract. It is compiled to
`packages/openapi/controller.openapi.json`, which is then converted to `.proto` and generated into Go and
TS Connect RPC clients (`task gen:api`, see the `project-pattern` skill). Because the
consumer is **Connect RPC**, not a REST client, the HTTP shape is fixed: every
operation is a POST to a path that encodes `package.Service/Method`. Getting the path
or verb wrong produces a proto service that doesn't match what the Go handler and the
frontend expect, so follow these rules exactly.

## Specs: controller, agent, worker

`protoforge.yaml` compiles three specs from one TypeSpec project. Each has its own
`@service` root, OpenAPI document and proto package, and its own caller:

| Spec | Entry | Output | Proto package | Caller and access level |
|---|---|---|---|---|
| `controller` | `src/controller/main.tsp` | `controller.openapi.json` | `services.controller.v1` | web UI and backupctl (`AccessAdmin`, the default) |
| `agent` | `src/agent/main.tsp` | `agent.openapi.json` | `services.agent.v1` | each agent (`AccessAgent`) |
| `worker` | `src/worker/main.tsp` | `worker.openapi.json` | `services.worker.v1` | the maintenance worker (`AccessWorker`) |

Put a new endpoint in the spec of the caller that uses it. Models are shared across specs
in `packages/proto/registry/models/v1`, so namespace names (`AgentModel`, `SyncModel`, `EnrollModel`, `WorkerSyncModel`)
must be unique across all three. Only the controller spec feeds the frontend (orval).

## Layout

```
openapi/
├── tspconfig.yaml
└── src/
    ├── common/                   # CommonError.*, CommonConnect.Empty, response helpers
    ├── _generated/
    │   ├── db.tsp                # GENERATED from drizzle — never edit
    │   └── db.augmented.tsp      # hand-written @@format / visibility on DbSchema.*
    ├── controller/
    │   ├── main.tsp              # @service ControllerServices; imports every feature folder
    │   └── <feature>/
    │       ├── main.tsp          # the interface: routes / operations
    │       └── model.tsp         # the models used by those operations
    ├── agent/                    # @service AgentServices: main.tsp (interface) + model.tsp
    └── worker/                   # @service WorkerServices: main.tsp (interface) + model.tsp
```

- One folder per controller feature, lowercase, singular, same name as the Go feature
  package and frontend folder (`agent`, `auth`). The agent and worker specs have a single
  interface each, declared in their `main.tsp`.
- `main.tsp` defines routing only; `model.tsp` defines models only. If a feature's
  models grow large you may split them into more files next to `model.tsp`, but
  `model.tsp` stays the entry point that `main.tsp` imports.
- Register a new controller feature by adding `import "./<feature>";` to
  `packages/openapi/src/controller/main.tsp` (importing a folder loads its `main.tsp`).
- Request fields that are lists must be optional (`runs?: Run[]`): protoforge tags
  required lists `validate:"required"`, and an empty JSON array arrives as a nil slice.
- A read-only DB column the client must send (e.g. the agent-chosen run `id`) has to be
  redeclared in the request model, because request bodies drop `Lifecycle.Read` fields.

## Rule 1: every operation is a POST with a body (or nothing)

Connect unary RPCs are `POST` with a JSON body. So:

- Always `@post`. Never `@get`, `@put`, `@patch`, `@delete`.
- No `@path`, `@query`, or `@header` parameters. Anything the RPC needs goes in
  the body model — including IDs (`NoteModel.Id`).
- Input is a single `@body body: <Model>`, or no parameters at all when the RPC
  takes nothing (e.g. `list()`, `me()`).
- An RPC with nothing to return responds with `CommonConnect.Empty`.

## Rule 2: route path is `/<package>.<Feature>Service/<Feature><Op>`

Connect's route format is `/<Package>.<Service>/<Method>`. In TypeSpec this maps to:

| Part | Value | Casing | Example |
|---|---|---|---|
| Package | the proto package of the spec | `services.<spec>.v1` | `services.controller.v1` |
| Service | `<InterfaceName>Service` | PascalCase | `NoteService` |
| Method | `<InterfaceName><OperationName>` | PascalCase | `NoteCreate`, `AuthUpdateMe` |

So `interface Note { create(...) }` → `@route("/services.controller.v1.NoteService/NoteCreate")`.

- The package is fixed by the spec the interface lives in (`services.controller.v1`,
  `services.agent.v1`, `services.worker.v1`); protoforge derives the real proto
  package from the spec name, so a mismatched route only misleads readers.
- The interface name is the PascalCase feature name; the TypeSpec operation name is
  camelCase (`create`, `updateMe`), and the method segment is the interface name
  followed by that operation name in PascalCase (`updateMe` → `AuthUpdateMe`).
  The feature comes first so methods group together in generated code.
- Every route in one interface uses the same service segment.

## Reference feature: `note`

The examples use the same `note` feature as `core-pattern` and `frontend-pattern`
(a signed-in user's private notes: `NoteCreate`, `NoteGet`, `NoteList`, `NoteDelete` on
`NoteService`), so this is the contract those skills' Go handler and React hooks
consume. The `notes` table has `id`, `userId`, `title`, `body`, `createdAt`, generated
as `DbSchema.NoteRow`.

### `packages/openapi/src/note/main.tsp`

```tsp
import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../common/error.tsp";
import "../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Note")
interface Note {
  @doc("Create a new note for the current user.")
  @post
  @route("/services.controller.v1.NoteService/NoteCreate")
  create(@body body: NoteModel.CreateRequest):
    | NoteModel.Base
    | CommonError.CreateCommonErrorAuth;

  @doc("Get one of the current user's notes by its ID.")
  @post
  @route("/services.controller.v1.NoteService/NoteGet")
  get(@body body: NoteModel.Id):
    | NoteModel.Base
    | CommonError.GetCommonErrorAuth;

  @doc("List the current user's notes, newest first.")
  @post
  @route("/services.controller.v1.NoteService/NoteList")
  list(): NoteModel.Base[] | CommonError.ListCommonErrorAuth;

  @doc("Delete one of the current user's notes by its ID.")
  @post
  @route("/services.controller.v1.NoteService/NoteDelete")
  delete(@body body: NoteModel.Id):
    | CommonConnect.Empty
    | CommonError.DeleteCommonErrorAuth;
}
```

Notes:
- The interface lives in `namespace ControllerServices;` (the `@service` namespace from the
  root `main.tsp`), not in the model namespace.
- `@tag("<Feature>")` matches the interface name.
- Every operation has a `@doc` — one sentence, ends with a period.
- Pick the error alias by operation kind (from `common/error.tsp`):

| Operation kind | Error alias |
|---|---|
| create / other writes that make something | `CommonError.CreateCommonErrorAuth` |
| get one | `CommonError.GetCommonErrorAuth` |
| list | `CommonError.ListCommonErrorAuth` |
| update | `CommonError.UpdateCommonErrorAuth` |
| delete | `CommonError.DeleteCommonErrorAuth` |

  If none fit, add a new alias in `common/error.tsp` following the same naming
  (`<Kind>CommonError<Variant>`) rather than inlining a union in the feature.

### `packages/openapi/src/note/model.tsp`

```tsp
import "@typespec/openapi";
import "@typespec/openapi3";
import "../_generated/db.augmented.tsp";

namespace NoteModel;

model Id {
  @doc("The ID of the note.")
  @example("123e4567-e89b-12d3-a456-426614174000")
  noteId: string;
}

@doc("A user's private note.")
model Base is OmitProperties<DbSchema.NoteRow, "userId">;

@doc("A request to create a new note.")
model CreateRequest is FilterVisibility<
  Base,
  #{ all: #[Lifecycle.Create] },
  "CreateRequest"
>;
```

`userId` is omitted from `Base` because the server takes it from the session and never
returns it. `id` and `createdAt` drop out of `CreateRequest` through their read-only
visibility in `db.tsp`, leaving `title` and `body`.

### Adding update (`NoteUpdate`)

The reference feature has no update. When one is needed, add an `UpdateRequest` that
spreads `Id` and makes the create fields optional, and route it like the others:

```tsp
// model.tsp
@doc("A request to update a note.")
model UpdateRequest {
  ...Id;
  ...FilterVisibility<
    OptionalProperties<CreateRequest>,
    #{ all: #[Lifecycle.Update] },
    "UpdateRequest"
  >;
}

// main.tsp, inside interface Note
  @doc("Update one of the current user's notes by its ID.")
  @post
  @route("/services.controller.v1.NoteService/NoteUpdate")
  update(@body body: NoteModel.UpdateRequest):
    | NoteModel.Base
    | CommonError.UpdateCommonErrorAuth;
```

If some create fields are immutable afterwards, wrap `CreateRequest` in
`OmitProperties<CreateRequest, "...">` before `OptionalProperties`.

## Model naming convention

Models are namespaced, so names inside the namespace are short and generic. Use these
exact names so every feature reads the same and generated proto/TS types are
predictable (`NoteModel.Base`, `NoteModel.CreateRequest`, ...).

| Name | Purpose | Shape |
|---|---|---|
| namespace `<Feature>Model` | Container for all of the feature's models | `NoteModel` |
| `Id` | Identifies one entity; body of get / delete; spread into update | single field `<feature>Id: string` (camelCase, e.g. `noteId`) with `@doc` + uuid `@example` |
| `Base` | The full entity as returned to the client | `is DbSchema.<Entity>Row` (from `_generated`), plus any computed/extra fields; use `OmitProperties` to hide secrets or server-only fields (e.g. `passwordHash`, `userId`) |
| `CreateRequest` | Body of create | `FilterVisibility<OmitProperties<Base, server-owned fields>, #{ all: #[Lifecycle.Create] }, "CreateRequest">` |
| `UpdateRequest` | Body of update | `...Id` + `FilterVisibility<OptionalProperties<...CreateRequest...>, #{ all: #[Lifecycle.Update] }, "UpdateRequest">` |
| `<Op>Request` | Body of any other operation | e.g. `ListRequest` (filters/pagination), `ArchiveRequest`, `LoginRequest` |
| `<Op>Response` | Return type when an op doesn't return `Base` / `Base[]` / `Empty` | e.g. `ListResponse`, `StatsResponse` |

Guidelines behind these:
- **Derive, don't redeclare.** `Base` builds on the generated `DbSchema.*Row`, and
  the request models build on `Base`/`CreateRequest`. That way a column added in
  `migration/` flows to every model after `task gen:api`, and the `@visibility`
  rules in `db.tsp` / `db.augmented.tsp` decide which fields appear in create vs
  update (read-only `id`, `createdAt` drop out automatically).
- The string third argument of `FilterVisibility` is the model's name; keep it equal
  to the model name so the emitted schema name is stable.
- Server-owned fields (owner, foreign keys set from the session, computed ids) are
  removed with `OmitProperties` in `Base` (if never returned) or `CreateRequest` (if
  returned but not client-settable); fields that are immutable after creation are
  additionally omitted in `UpdateRequest`.
- Every field you declare by hand gets `@doc` and an `@example`.
- Every model gets a `@doc` describing it ("A user's private note.", "A request to ...").
- Need a new format or visibility on a DB column? Put an `@@format(...)` /
  `@@visibility(...)` augmentation in `_generated/db.augmented.tsp` — never edit
  `_generated/db.tsp`, it is regenerated.
- Shared models used across features belong in `common/`, in a `Common<Thing>`
  namespace, not in another feature's `model.tsp`.

## Checklist for a new feature

1. Make sure the table exists in `packages/migration/src/schema` and `DbSchema.<Entity>Row` is
   in `_generated/db.tsp` (run `task gen:preview` if not).
2. Create `packages/openapi/src/controller/<feature>/model.tsp` with `namespace <Feature>Model;` and the
   models you need (`Id`, `Base`, `CreateRequest`, `UpdateRequest`, ...).
3. Create `packages/openapi/src/controller/<feature>/main.tsp` with `interface <Feature>` in
   `namespace ControllerServices;`, one `@post` + `@route` + `@doc` per operation.
4. Check every route: `/<package>.<Feature>Service/<Feature><Op>`, same service
   segment throughout, no GET/path/query params.
5. Add `import "./<feature>";` to `packages/openapi/src/controller/main.tsp`.
6. Compile: `pnpm --dir openapi exec tsp compile src/controller/main.tsp` (or `task gen:api` to run the
   full pipeline to proto + clients). Fix any diagnostics before moving on to the
   Go handler (`core-pattern`) and frontend (`frontend-pattern`).
