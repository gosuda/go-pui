// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

#version 450
#extension GL_GOOGLE_include_directive : require

#include "common.glsl"
#include "shadow.glsl"
#include "inset_shadow.glsl"

layout(std430, set = 0, binding = 0) readonly buffer Shadows { InsetShadow shadows[]; };
layout(set = 1, binding = 0) uniform Viewport { vec2 viewport_size; int first_instance; };

layout(location = 0) flat out int shadow_id;
layout(location = 1) flat out PreparedBlurredRoundedRect prepared;

void main() {
  InsetShadow shadow = shadows[first_instance + gl_InstanceIndex];
  vec2 position = clipped_vertex(gl_VertexIndex, shadow.bounds, shadow.content_mask);
  prepared = prepare_blurred_rounded_rect(
      shadow.hole.zw, shadow.hole_radii, shadow.blur_radius.x);
  shadow_id = first_instance + gl_InstanceIndex;
  gl_Position = to_device_position(position, viewport_size);
}
