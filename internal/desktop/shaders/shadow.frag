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

layout(std430, set = 2, binding = 0) readonly buffer Shadows { Shadow shadows[]; };

layout(location = 0) flat in int shadow_id;
layout(location = 1) flat in PreparedBlurredRoundedRect prepared;
layout(location = 0) out vec4 result;

void main() {
  Shadow shadow = shadows[shadow_id];
  vec2 center_to_point = gl_FragCoord.xy - shadow.bounds.xy - shadow.bounds.zw / 2.;
  float alpha;
  if (shadow.blur_radius.x == 0.) {
    alpha = saturate(0.5 - quad_sdf(center_to_point, shadow.bounds.zw, shadow.corner_radii));
  } else {
    alpha = blurred_rounded_rect(center_to_point, prepared);
  }
  result = vec4(shadow.color.rgb, shadow.color.a * alpha);
}
