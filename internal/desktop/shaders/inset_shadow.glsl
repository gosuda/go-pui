// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

// This matches the struct in internal/scene.
struct InsetShadow {
  vec4 bounds;
  vec4 corner_radii;
  vec4 hole;
  vec4 hole_radii;
  vec4 color;
  vec4 content_mask;
  vec4 blur_radius; // only x is used
};
