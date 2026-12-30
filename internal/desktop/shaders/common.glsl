// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

// Shared by the shaders in this directory.

float saturate(float x) { return clamp(x, 0.0, 1.0); }

vec2 unit_vertex(int vertex_id) {
  return vec2(float(vertex_id & 1), 0.5 * float(vertex_id & 2));
}

vec4 to_device_position(vec2 position, vec2 viewport_size) {
  return vec4(position / viewport_size * vec2(2., -2.) + vec2(-1., 1.), 0., 1.);
}

// Returns a corner of the part of bounds that is inside mask.
vec2 clipped_vertex(int vertex_id, vec4 bounds, vec4 mask) {
  vec2 origin = max(bounds.xy, mask.xy);
  vec2 corner = min(bounds.xy + bounds.zw, mask.xy + mask.zw);
  return origin + unit_vertex(vertex_id) * max(corner - origin, 0.);
}

// Selects the corner value based on the quadrant.
float pick_corner(vec2 center_to_point, vec4 corners) {
  if (center_to_point.x < 0.) {
    return center_to_point.y < 0. ? corners.x : corners.w;
  }
  return center_to_point.y < 0. ? corners.y : corners.z;
}

// Signed distance to a rounded corner's quad: negative inside, positive outside.
float quad_sdf_impl(vec2 corner_center_to_point, float corner_radius) {
  if (corner_radius == 0.0) {
    return max(corner_center_to_point.x, corner_center_to_point.y);
  }
  return length(max(vec2(0.0), corner_center_to_point)) +
         min(0.0, max(corner_center_to_point.x, corner_center_to_point.y)) -
         corner_radius;
}

float quad_sdf(vec2 center_to_point, vec2 size, vec4 corner_radii) {
  float corner_radius = pick_corner(center_to_point, corner_radii);
  return quad_sdf_impl(abs(center_to_point) - size / 2.0 + corner_radius, corner_radius);
}

// This approximates distance to the nearest point to a quarter ellipse in a way
// that is sufficient for anti-aliasing when the ellipse is not very eccentric.
// The components of `position` are expected to be positive.
//
// Negative on the outside and positive on the inside.
float quarter_ellipse_sdf(vec2 position, vec2 radii) {
  float unit_circle_sdf = length(position / radii) - 1.0;
  return unit_circle_sdf * (radii.x + radii.y) * -0.5;
}

vec4 over(vec4 below, vec4 above) {
  float alpha = above.a + below.a * (1.0 - above.a);
  vec3 premultiplied = above.rgb * above.a + below.rgb * below.a * (1.0 - above.a);
  return vec4(premultiplied / (alpha == 0.0 ? 1.0 : alpha), alpha);
}
