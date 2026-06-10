# imagine

Generate images from the command line with Google Gemini (the Nano Banana
models). It's a single binary with no runtime dependencies.

```console
$ imagine "a cat wearing a top hat"
Generating with gemini-3.1-flash-image…
a-cat-wearing-a-top-hat.jpg
```

## Install

Download a binary from the [releases page](https://github.com/betaflag/imagine/releases)
and put it on your `PATH`, or build from source:

```sh
go install github.com/betaflag/imagine/cmd/imagine@latest
```

## Setup

Get an API key at <https://aistudio.google.com/apikey>, then:

```sh
imagine auth login
```

This checks the key against the API and saves it to
`~/.config/imagine/config.toml` with `0600` permissions. The path respects
`$XDG_CONFIG_HOME` and is the same on every OS.

You can also set `$GEMINI_API_KEY` or `$IMAGINE_API_KEY`. Environment
variables win over the config file, which is useful in CI.

## Usage

```sh
imagine "a cat wearing a top hat"                  # bare prompt
imagine gen "wide mountain landscape" -a 16:9 -s 4K -o hero.png
imagine gen "app icon, flat design" -m gemini-3-pro-image
cat prompt.txt | imagine gen -                     # prompt from stdin
imagine models                                     # list models and what they accept
imagine config set default_model gemini-3-pro-image
imagine auth status
```

`imagine --help` and `imagine <command> --help` document everything else.

### Models

| Model | Name | Use it for |
|---|---|---|
| `gemini-3.1-flash-image` (default) | Nano Banana 2 | Most things. Fast, cheap, supports 512px output |
| `gemini-3-pro-image` | Nano Banana Pro | Text inside images, complicated prompts |
| `gemini-2.5-flash-image` | Nano Banana | Previous generation, still served |

`imagine models` prints the live list with supported sizes and aspect
ratios. Trust that over this table; models change faster than READMEs.

## Scripting

The tool never asks for input when stdin isn't a terminal, so it works in
scripts and with AI agents:

- `--json` on `gen` and `models` prints one JSON object to stdout. Progress
  goes to stderr, so stdout stays parseable.
- Without `--json`, `gen` prints only the output path to stdout:
  `open "$(imagine gen 'a sunset')"`.
- Exit codes: 0 success, 1 usage or validation error, 2 authentication
  error, 3 API or network error.
- Validation errors list every valid value for the flag you got wrong.
- In automation, authenticate with `$GEMINI_API_KEY` or
  `echo "$KEY" | imagine auth login`.

```console
$ imagine gen "a red cube" -a 16:9 --json
{"output":"/work/a-red-cube.jpg","model":"gemini-3.1-flash-image","aspect_ratio":"16:9","mime_type":"image/jpeg"}
```

## Configuration

`imagine config path` prints where the config file lives. There are two
keys: `api_key`, set by `imagine auth login`, and `default_model`, set by
`imagine config set default_model <id>`.

## Development

```sh
go test ./...
go build ./cmd/imagine
```

Pushing a `v*` tag triggers a GitHub Actions release. goreleaser builds
binaries for macOS, Linux, and Windows on amd64 and arm64.

## License

MIT
