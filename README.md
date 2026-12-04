# m3u8

A Go library that reads and writes [HLS](https://datatracker.ietf.org/doc/html/draft-pantos-hls-rfc8216bis) playlists: text to struct, and struct back to text.

> **Status:** early. Parsing and writing work for both playlist types; the API may still change.

> **Disclaimer:** this repository is an experiment with dynamic workflows.

## Goals

- **Parse:** turn `.m3u8` text into Go structs.
- **Serialize:** turn those structs back into valid `.m3u8` text.
- **Round trip:** parsing, writing and parsing again gives the same structs.
- **Validate:** list the MUST rules of the spec that a playlist breaks and that parsing does not check.
- **Both playlist types:** multivariant (also called master) and media playlists.

## Install

Needs the Go version set in [go.mod](go.mod), or newer.

```sh
go get github.com/gbchd/m3u8
```

## Development

Linting needs [golangci-lint](https://golangci-lint.run) v2. Run these checks before every commit:

```sh
test -z "$(gofmt -l .)" && go vet ./... && go build ./... && golangci-lint run ./... && go test -race ./...
```

## Releasing

Versions follow [semver](https://semver.org), start at `v0.0.1` and are listed in [CHANGELOG.md](CHANGELOG.md). [release-please](https://github.com/googleapis/release-please) works them out from the Conventional Commits on `main`:

- After every push to `main`, it opens or updates a pull request titled `chore(release): vX.Y.Z` that bumps the version and adds the new entries to `CHANGELOG.md`.
- Merging that pull request is the release: the workflow then creates the `vX.Y.Z` tag and the GitHub release. Do not push version tags by hand.

Before `v1.0.0`, a `feat` bumps the minor version, a `fix` the patch, and a breaking change (`feat!:` or a `BREAKING CHANGE:` footer) the minor. To pick a version yourself, add a `Release-As: 0.2.0` footer to a commit on `main`. Going to `v2.0.0` or later also needs the module path in [go.mod](go.mod) to end in `/v2` (`/v3`, and so on), as Go requires.

## License

[MIT](LICENSE)
