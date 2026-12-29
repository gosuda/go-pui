# Porting rules

Rules for bringing code from [GPUI](https://github.com/zed-industries/gpui) into go-pui. Translating Rust to Go does not remove the original license, so treat translated code as derived from its source.

This is project policy, not legal advice.

## When to port

go-pui implements GPUI's features in Go. Translating GPUI's code is one way to get there, not the goal. For each feature, prefer in this order:

1. The Go standard library, a dependency the module already has, or a platform API.
2. A maintained Go library with a compatible license.
3. New Go code written for the behavior that go-pui needs.
4. Translated code, when the exact algorithm matters and nothing above fits.

Performance decides between them. Measure code that runs every frame with a benchmark before choosing or replacing it. The rules below apply only to copied or translated code.

## Allowed sources

- Port only from `zed-industries/gpui`, at a commit you can name.
- Do not copy or translate code from the Zed editor repository, `zed-industries/zed`. It contains GPL-licensed code, which does not fit an Apache-2.0-only project.
- Do not copy GPUI's fonts, images or SVG files. Some have other licenses, including CC BY-SA 3.0 and font licenses.
- For any other source, check its license before copying and record it as described below.

## File header

Start every Go or shader file that contains ported code with this header. Use the real source path and full commit hash, and list every source file when there is more than one.

```go
// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/<commit>/<path>
```

Leave a blank line between the header and the `package` clause so that it does not become package documentation. Files written without copying or translating GPUI code do not need the header.

## Third-party code inside GPUI

Some GPUI code comes from other projects. Before porting a file, search it for `Copyright`, `SPDX`, `Adapted from`, `Copied from`, `Derived from`, `Taken from` and `Based on`. When the ported part has such a notice:

1. Keep the original copyright notice and source link next to the ported code.
2. Add the full license text as `third_party/licenses/<project>/LICENSE`. Include the project's `NOTICE` file when it has one that applies.
3. Add the project, its copyright and its license to [NOTICE](../NOTICE).

Known cases, from a comment search of GPUI at commit [`65540dc`](https://github.com/zed-industries/gpui/tree/65540dc32469966a7504550f8c730b05b355ec56). The list may be incomplete. Licenses are those the projects showed on 2026-12-29; confirm the license at the revision you use.

| Part of GPUI | Origin | License |
|---|---|---|
| Coverage estimate in the Metal, D3D11 and wgpu shaders | [Slug](https://github.com/EricLengyel/Slug) | MIT or Apache-2.0 |
| Blurred rounded rectangle in the shadow shaders | [Raph Levien's blog](https://github.com/raphlinus/raphlinus.github.io) | Apache-2.0 |
| Text contrast and gamma correction in `gpui`, D3D11 and wgpu | [Microsoft Terminal](https://github.com/microsoft/terminal) | MIT |
| macOS `display_link.rs` | [display-link](https://github.com/BrainiumLLC/display-link) | MIT |
| macOS autofill workaround in `platform.rs` | [Ghostty](https://github.com/ghostty-org/ghostty) | MIT |
| X11 `clipboard.rs` | [arboard](https://github.com/1Password/arboard) | MIT or Apache-2.0 |
| X11 `mode_refresh_rate` | [winit](https://github.com/rust-windowing/winit) | Apache-2.0 |
| Windows `destination_list.rs` | [windows-rs](https://github.com/microsoft/windows-rs) | MIT or Apache-2.0 |
| `http_client` `async_body.rs` | [isahc](https://github.com/sagebind/isahc) | MIT |

[Taffy](https://github.com/DioxusLabs/taffy), GPUI's layout engine, is a separate MIT-licensed project. `internal/layout` is ported from v0.16.1, the version GPUI pins. Start its files with the Taffy header used there, and port from the same commit.

Slug's README says its patent has been dedicated to the public domain and requires credit in distributed software. Check the current README before porting that shader code.

## Pull requests

Name each source file and commit in the pull request, and complete the "Ported code" section of the [pull request template](../.github/PULL_REQUEST_TEMPLATE.md).
