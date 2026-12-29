# Contributing to go-pui

go-pui is in early development. Feedback on the [proposed API](README.md#proposed-api) and the [open questions](README.md#open-questions) is as useful as code.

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

The public API is one package in the repository root, as in Ebitengine and Bubble Tea. Everything else is under `internal/`.

| Place | Contents |
|---|---|
| `app.go`, `window.go`, `entity.go` | Application, windows and state |
| `element.go`, `div.go`, `style.go`, `text.go` | Elements and their styles |
| `interactivity.go`, `mouse.go`, `keyboard.go`, `focus.go`, `input.go` | Events, focus and text input |
| `canvas.go`, `color.go`, `geometry.go`, `linecache.go` | Painting and basic types |
| `internal/layout` | Flexbox and block layout |
| `internal/text` | Shaped text and line wrapping |
| `internal/scene` | Primitives passed to the renderer |
| `internal/macos` | AppKit, Core Text and Metal |
| `examples/` | One runnable program per directory |

Name a file after its subject, and put its main type first. Tests go next to the code, in `<subject>_test.go`. Keep platform code out of the root, and add a package under `internal/` only when it can be used without its callers' types.

## Checks

Run these on macOS before you open a pull request that changes Go code:

```sh
gofmt -l .
go vet ./...
go test ./...
```

`gofmt -l .` must print nothing. The tests briefly open windows, so run them in a logged-in desktop session.

## Commits

Start the subject with a type, then a short imperative description: `docs: add porting rules`. Use `feat`, `fix`, `docs`, `test`, `refactor`, `build`, `ci` or `chore`.

## Ported code

Read [PORTING.md](PORTING.md) before copying or translating code from GPUI or any other project. It covers allowed sources, file headers and third-party notices.

## License

Contributions are accepted under [Apache-2.0](LICENSE), as described in section 5 of the license.
