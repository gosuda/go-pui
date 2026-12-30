// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

struct Glyph {
  vec4 bounds;
  vec4 content_mask;
  vec4 tile;
  vec4 color;
};

// Glyphs are drawn at the size of their image, so no filtering is needed.
vec4 read_tile(Glyph glyph, vec2 position, sampler2D page) {
  return texelFetch(page, ivec2(position - glyph.bounds.xy + glyph.tile.xy), 0);
}
