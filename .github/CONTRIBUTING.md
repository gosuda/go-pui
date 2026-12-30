# Contributing to go-pui

go-pui is in early development. Feedback on the [proposed API](../README.md#proposed-api) and the [open questions](../README.md#open-questions) is as useful as code.

## Issues

- Search existing issues first, and keep each issue to one topic.
- Use the bug report form for wrong behavior, build failures and documentation errors.
- Use the proposal form for API changes, features and answers to the open questions.
- Ask general questions on [Discord](https://discord.gg/SxSXVkp9JB).
- Report vulnerabilities privately, as described in [SECURITY.md](SECURITY.md).

Open an issue before you start a new public API, a new dependency, a new platform or a large port. Small fixes can go straight to a pull request.

## Pull requests

1. Branch from `main` and open the pull request against `main`.
2. Keep one concern in each pull request. Leave unrelated refactoring and formatting out.
3. Say what changed and why, and link the related issue.
4. Add tests for behavior changes. If something cannot be tested automatically, describe the manual check.
5. List the checks you ran, with the operating system and architecture. Say what you did not test.
6. For visible UI changes, include a screenshot or recording.
7. Update the documentation that the change affects.
8. Open a draft while the work is incomplete.

You may use AI tools, but you are responsible for the result. Review and understand the change, and check where its code came from.

## Code layout

| Place | Contents |
|---|---|
| `gui/` | The public API, as one package |
| `internal/layout` | Flexbox and block layout |
| `internal/text` | Shaped text and line wrapping |
| `internal/scene` | Primitives passed to the renderer |
| `internal/shelf` | Placement of images in the pages of a texture atlas |
| `internal/platform` | Types that every operating system's package shares with `gui` |
| `internal/system` | Chooses the package for the operating system |
| `internal/macos` | AppKit, Core Text and Metal |
| `internal/desktop` | Windows, input, drawing, text and SVG on Linux and Windows through SDL, go-text and okage, and accessibility through D-Bus on Linux and UI Automation on Windows |
| `examples/` | One runnable program per directory |
| `docs/` | Rules and design documents |

Keep Go files out of the repository root. Name a file after its subject, and put its main type first. Tests go next to the code, in `<subject>_test.go`. Keep platform code out of `gui/`, and add a package under `internal/` only when it can be used without its callers' types.

## Checks

Run these on macOS, Linux or Windows before you open a pull request that changes Go code:

```sh
gofmt -l .
go vet ./...
go test ./...
```

`gofmt -l .` must print nothing. The tests briefly open windows, so run them in a logged-in desktop session.

[CI](workflows/ci.yml) runs these checks on every pull request, on arm64 and amd64 Macs, on Linux and on Windows. It also runs the tests with the race detector and without cgo, and checks that `go.mod` is tidy.

## Commits

Start the subject with a type, then a short imperative description: `docs: add porting rules`. Use `feat`, `fix`, `docs`, `test`, `refactor`, `build`, `ci` or `chore`.

## Ported code

Read [PORTING.md](../docs/PORTING.md) before copying or translating code from another project. It covers allowed sources, file headers and third-party notices.

## License

Contributions are accepted under [Apache-2.0](../LICENSE), as described in section 5 of the license.
