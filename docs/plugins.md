# Writing a plugin

Plugins are Go code compiled into the binary: a **carrier** (file hoster: 1fichier…) or a **forwarder**
(debrid service: AllDebrid…). They live in `internal/plugin/<name>/` and know nothing about the database
or the dock: they receive a link (and possibly an already decrypted account) and return a direct link or
a classified error.

## The interfaces

```go
// internal/plugin/plugin.go
type Hoster interface {
    Name() string                 // stable lowercase identifier: "1fichier"
    Title() string                // display name
    Domains() []string            // recognised domains, the main one first
    Match(u *url.URL) bool        // is this link for me?
    FreeSlots() int               // parcels at a time without a subscription (0 = no limit)
    Check(ctx context.Context, link string) (FileInfo, error)
    Resolve(ctx context.Context, link, password string, acc *Account) (Delivery, error) // nil acc = free
    AccountInfo(ctx context.Context, acc Account) (AccountStatus, error)
}

type Debrid interface {
    Name() string
    Title() string
    Hosts(ctx context.Context, acc Account) ([]string, error) // supported domains
    Unrestrict(ctx context.Context, link, password string, acc Account) (Delivery, error)
    AccountInfo(ctx context.Context, acc Account) (AccountStatus, error)
}
```

`Delivery` carries the direct link and, when the service provides them: the file name, its size and the
maximum number of connections (`MaxSegments`). A forwarder fills `Via` with its display name. `Header`
holds the headers the file server expects (cookie, referer…); `Decrypt` returns the keystream of files the
carrier encrypts (MEGA), from any offset, so resume and segments keep working.

### Optional interfaces

- **Accounts**: a carrier declares what its account is made of with `Credentials() plugin.Credentials`:
  `CredKey` (API key, the default), `CredLoginPassword`, `CredLoginKey` (user name + password or premium
  key, in `Account.Login` and `Account.APIKey`) or `CredNone` (public links only: the Carriers screen
  shows no account form).
- **Folders**: a carrier that also opens folder links implements `plugin.Folder`
  (`IsFolder(u)`, `List(ctx, link, password, acc)`). The listed files replace the folder link in the
  shipment, as a consignment split into parcels; each is then resolved on its own. An `Entry` gives its
  subfolder in `Dir` ("a/b") when `List` walks the whole tree itself (MEGA), or is a subfolder link
  with `Folder: true` when it does not (Google Drive, MediaFire): Fret then opens it in turn. Either
  way the warehouse gets the same tree.
- **Web pages**: for carriers without an API, `plugin.Forms`, `plugin.FindForm`, `plugin.Attrs`,
  `plugin.ParseSize` and `plugin.Text` read HTML forms, attributes and sizes.

## Classifying errors

The dock decides what happens next from the error kind (`plugin.Errorf(kind, …)`):

| Kind | What the dock does |
| --- | --- |
| `ErrTemporary` | Missed delivery: new attempt later (the `Wait` field is honoured) |
| `ErrWait` | Held at customs until `Wait` is over (wait imposed by the hoster) |
| `ErrOffline` | Return to sender (dead link) |
| `ErrPassword` | Held: password required |
| `ErrPremium` | Held: subscribers only |
| `ErrAuth` | Key refused: the account is marked "Refused", Fret moves on to the next option |
| `ErrQuota` | Limit reached: the account is set aside for an hour |
| `ErrUnsupported` | This forwarder does not take this link: Fret tries the next option |
| `ErrPermanent` | Held: action needed |

An unclassified error is treated as temporary.

## HTTP calls

`plugin.Web` provides a client with short timeouts and Fret's User-Agent, JSON or form bodies, the
`Authorization: Bearer` header and network errors already classified (and stripped of the URL, which may
contain a key). A plugin exposes its base address in a field (`Base`, `API`…) so tests can replace it with
an `httptest` server.

## Registering it

In `internal/app/app.go`:

```go
registry := plugin.NewRegistry(
    []plugin.Hoster{onefichier.New(pluginWeb), /* … */ myhoster.New(pluginWeb)},
    []plugin.Debrid{alldebrid.New(pluginWeb), realdebrid.New(pluginWeb)},
)
```

The **Carriers** screen shows it right away. To give it a colour, initials and the "where to find the key"
help, add it to `brand` in `web/src/routes/(app)/carriers/+page.svelte` and its `carrier.help.<name>`
texts to `web/src/lib/i18n/en.ts` and `fr.ts`.

## Testing it

Tests must never call the real service: imitate it with `httptest.NewServer` and responses copied from
the official documentation. See `internal/plugin/alldebrid/alldebrid_test.go`: direct link, delayed link,
wrong key, and one case per documented error code. `internal/plugin/plugintest` provides a ready-made fake
service (canned replies per route, recorded requests).

For a one-off check against the real service, use a demo key when the service publishes one (AllDebrid:
`staticDemoApikeyPrem`), never a personal key in the repository.
