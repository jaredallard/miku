# discordgo

A patched copy of [discordgo](https://github.com/bwmarrin/discordgo)
v0.29.0, used through a `replace` directive in miku's `go.mod`.
Only the non-test Go sources, `go.mod` and `LICENSE` are kept.

## Patches

- `structs.go`: `IdentifyProperties` sends `os`, `browser` and `device`
  instead of `$os`, `$browser` and `$device`. Fluxer closes the gateway
  with `4002: Invalid identify payload` when the keys are prefixed, and
  Discord documents them without the prefix.
- `message.go`: `MessageSend.Embeds` is `omitempty`. Fluxer rejects
  messages with `"embeds": null` (`400 INVALID_FORM_BODY`), which is
  what a message without embeds sent. Discord treats an omitted
  `embeds` the same as an empty one.

- `restapi.go`: `unmarshal` treats an empty response body as success.
  Fluxer answers some requests (e.g., `DELETE /channels/{id}`) with
  `204` and no body where Discord returns the changed object, which
  made those calls fail with `unexpected end of JSON input`.

- `structs.go`, `state.go`: `VoiceState` has a `ConnectionID`, and the
  state cache keeps a voice state per user _and_ connection. A Fluxer
  user can be in voice on several connections at once, and one of them
  leaving used to remove the user from voice entirely. Discord has no
  connection IDs, so it still gets one voice state per user.

Search for `miku:` to find every change.

`mise run fmt` also reformats some doc comments in this copy (gofmt's
doc comment rules). Those changes are comment-only and expected.

## Updating

1. Copy the non-test `.go` files, `go.mod` and `LICENSE` from the new
   discordgo release over this directory.
2. Re-apply the patches above, then run `mise run fmt`.
3. Check `internal/platform/fluxer.go`'s `setEndpoints` against the new
   `endpoints.go`.
