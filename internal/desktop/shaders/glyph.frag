// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

#version 450
#extension GL_GOOGLE_include_directive : require

#include "glyph.glsl"

layout(set = 2, binding = 0) uniform sampler2D page;
layout(std430, set = 2, binding = 1) readonly buffer Glyphs { Glyph glyphs[]; };

layout(location = 0) flat in int glyph_id;
layout(location = 0) out vec4 result;

void main() {
  Glyph glyph = glyphs[glyph_id];
  result = glyph.color;
  result.a *= read_tile(glyph, gl_FragCoord.xy, page).r;
}
