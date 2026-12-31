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

layout(std430, set = 2, binding = 0) readonly buffer Shadows { InsetShadow shadows[]; };

layout(location = 0) flat in int shadow_id;
layout(location = 1) flat in PreparedBlurredRoundedRect prepared;
layout(location = 0) out vec4 result;

void main() {
  InsetShadow shadow = shadows[shadow_id];
  vec2 center_to_point = gl_FragCoord.xy - shadow.bounds.xy - shadow.bounds.zw / 2.;
  float inside = saturate(0.5 - quad_sdf(center_to_point, shadow.bounds.zw, shadow.corner_radii));
  vec2 hole_to_point = gl_FragCoord.xy - shadow.hole.xy - shadow.hole.zw / 2.;
  float alpha;
  if (shadow.blur_radius.x == 0.) {
    // Subtracting leaves nothing at the corners if the hole covers the shape.
    alpha = max(inside - saturate(0.5 - quad_sdf(hole_to_point, shadow.hole.zw, shadow.hole_radii)), 0.);
  } else {
    alpha = inside * saturate(1. - blurred_rounded_rect(hole_to_point, prepared));
  }
  result = vec4(shadow.color.rgb, shadow.color.a * alpha);
}
