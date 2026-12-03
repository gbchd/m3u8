# m3u8

A Go library that parses HLS playlists into structs and serializes them back. The goals are in [README.md](README.md).

## Rules

- **Spec first.** Tag and attribute behavior follows [rfc8216bis](https://datatracker.ietf.org/doc/html/draft-pantos-hls-rfc8216bis), the draft that replaces RFC 8216. Name the section in a comment where the code is surprising without it.
- **Round trip.** Every tag is added to the parser and the serializer in the same change, with a test that parses, serializes, parses again and compares the two structs.
- **Untrusted input.** Playlists come from the network: malformed text returns an error naming the line number.
- **Dependencies.** Use the standard library. Ask before adding a module.
- **Fixtures.** Playlists used by tests live in `testdata/*.m3u8`. Git keeps their line endings byte for byte, so CRLF files stay CRLF.

## Before every commit

Run the checks in the README's Development section and commit only when all of them pass. Commit messages follow Conventional Commits (`feat(parser): ...`).
