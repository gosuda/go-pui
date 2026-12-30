// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

#version 450
#extension GL_GOOGLE_include_directive : require

#include "common.glsl"
#include "quad.glsl"

layout(std430, set = 2, binding = 0) readonly buffer Quads { Quad quads[]; };

layout(location = 0) flat in int quad_id;
layout(location = 0) out vec4 result;

void main() {
  Quad quad = quads[quad_id];
  vec2 half_size = quad.bounds.zw / 2.0;
  vec2 center_to_point = gl_FragCoord.xy - quad.bounds.xy - half_size;

  // Signed distance field threshold for inclusion of pixels. 0.5 is the
  // minimum distance between the center of the pixel and the edge.
  const float antialias_threshold = 0.5;

  float corner_radius = pick_corner(center_to_point, quad.corner_radii);

  // Width of the nearest borders
  vec2 border = vec2(
      center_to_point.x < 0.0 ? quad.border_widths.w : quad.border_widths.y,
      center_to_point.y < 0.0 ? quad.border_widths.x : quad.border_widths.z);

  // 0-width borders are reduced so that `inner_sdf >= antialias_threshold`.
  // The purpose of this is to not draw antialiasing pixels in this case.
  vec2 reduced_border = vec2(
      border.x == 0.0 ? -antialias_threshold : border.x,
      border.y == 0.0 ? -antialias_threshold : border.y);

  // Vector from the corner of the quad bounds to the point, after mirroring
  // the point into the bottom right quadrant. Both components are <= 0.
  vec2 corner_to_point = abs(center_to_point) - half_size;

  // Vector from the point to the center of the rounded corner's circle, also
  // mirrored into bottom right quadrant.
  vec2 corner_center_to_point = corner_to_point + corner_radius;

  // Vector from straight border inner corner to point.
  vec2 inner_corner_to_point = corner_to_point + reduced_border;

  float outer_sdf = quad_sdf_impl(corner_center_to_point, corner_radius);

  // Approximate signed distance to the inside edge of the border. It is
  // negative within the border and positive inside it.
  float inner_sdf;
  if (corner_center_to_point.x <= 0.0 || corner_center_to_point.y <= 0.0) {
    // Straight borders
    inner_sdf = -max(inner_corner_to_point.x, inner_corner_to_point.y);
  } else if (inner_corner_to_point.x > 0.0 || inner_corner_to_point.y > 0.0) {
    // Points that must be outside the inner edge
    inner_sdf = -1.0;
  } else if (reduced_border.x == reduced_border.y) {
    // Circular inner edge
    inner_sdf = -(outer_sdf + reduced_border.x);
  } else {
    vec2 ellipse_radii = max(vec2(0.0), vec2(corner_radius) - reduced_border);
    inner_sdf = quarter_ellipse_sdf(corner_center_to_point, ellipse_radii);
  }

  vec4 color = quad.background;
  if (max(inner_sdf, outer_sdf) < antialias_threshold) {
    vec4 border_color = quad.border_color;
    border_color.a *= saturate(antialias_threshold - inner_sdf);
    color = over(color, border_color);
  }
  color.a *= saturate(antialias_threshold - outer_sdf);
  result = color;
}
