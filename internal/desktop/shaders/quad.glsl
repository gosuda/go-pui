// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

// This matches the struct in internal/scene.
struct Quad {
  vec4 bounds;        // x, y, width, height
  vec4 corner_radii;  // top left, top right, bottom right, bottom left
  vec4 border_widths; // top, right, bottom, left
  vec4 background;
  vec4 border_color;
  vec4 content_mask;
};
