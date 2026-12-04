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

## License

[MIT](LICENSE)
