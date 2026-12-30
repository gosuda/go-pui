// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

// The fragment shader for quads. Define DASHED for dashed borders.

#include "common.glsl"
#include "quad.glsl"

layout(std430, set = 2, binding = 0) readonly buffer Quads { Quad quads[]; };

layout(location = 0) flat in int quad_id;
layout(location = 0) out vec4 result;

#ifdef DASHED
// Returns the slower of the dash velocities of the two sides of a corner, which
// has the larger dashes. The velocity of a side without a border is 0.
float corner_dash_velocity(float a, float b) {
  return a == 0.0 ? b : b == 0.0 ? a : min(a, b);
}

// Returns how much of the border to draw at a point. Positions along the border
// are in dash periods: a dash of two border widths and a gap of one. A velocity
// is the number of periods per pixel.
float border_dash(Quad quad, vec2 position, vec2 center_to_point,
                  vec2 corner_center_to_point, float corner_radius, vec2 border) {
  const float dash_length = 2.0 / 3.0;
  vec2 size = quad.bounds.zw;
  vec4 radii = quad.corner_radii;
  // At a corner between a side with a border and one without, use the first.
  bool is_horizontal = border.x == 0.0 ||
      (border.y != 0.0 && corner_center_to_point.x < corner_center_to_point.y);

  float t;      // position of the point
  float period; // adjusted so that the dashes fit
  float velocity;
  if (max(max(radii.x, radii.y), max(radii.z, radii.w)) == 0.0) {
    // Each side starts and ends with a dash.
    velocity = 1.0 / (3.0 * (is_horizontal ? border.y : border.x));
    t = (is_horizontal ? position.x : position.y) * velocity;
    period = (is_horizontal ? size.x : size.y) * velocity - dash_length;
    if (period <= dash_length) {
      return 1.0;
    }
  } else {
    // The dashes run clockwise around the whole border, from the left end of the
    // top side. Sides are in the order top, right, bottom, left, and corners in
    // the order top left, top right, bottom right, bottom left.
    vec4 widths = quad.border_widths;
    vec4 sides = vec4(
        widths.x == 0.0 ? 0.0 : 1.0 / (3.0 * widths.x),
        widths.y == 0.0 ? 0.0 : 1.0 / (3.0 * widths.y),
        widths.z == 0.0 ? 0.0 : 1.0 / (3.0 * widths.z),
        widths.w == 0.0 ? 0.0 : 1.0 / (3.0 * widths.w));
    vec4 corners = vec4(
        corner_dash_velocity(sides.x, sides.w), corner_dash_velocity(sides.x, sides.y),
        corner_dash_velocity(sides.z, sides.y), corner_dash_velocity(sides.z, sides.w));
    vec4 side_lengths = (size.xyxy - radii.xyzw - radii.yzwx) * sides;
    vec4 corner_lengths = radii * (3.14159265 / 2.0) * corners;

    float right = side_lengths.x + corner_lengths.y; // where the right side starts
    float bottom_right = right + side_lengths.y;
    float bottom_left = bottom_right + corner_lengths.z + side_lengths.z;
    float left = bottom_left + corner_lengths.w;
    float top_left = left + side_lengths.w;
    period = top_left + corner_lengths.x;

    bool is_left = center_to_point.x < 0.0;
    bool is_top = center_to_point.y < 0.0;
    if (corner_center_to_point.x >= 0.0 && corner_center_to_point.y >= 0.0) {
      // The angle is 0 at the left and right sides.
      velocity = pick_corner(center_to_point, corners);
      float along = atan(corner_center_to_point.y, corner_center_to_point.x) *
                    corner_radius * velocity;
      if (is_left) {
        t = is_top ? top_left + along : left - along;
      } else {
        t = is_top ? right - along : bottom_right + along;
      }
    } else if (is_horizontal) {
      velocity = is_top ? sides.x : sides.z;
      t = is_top ? (position.x - radii.x) * velocity
                 : bottom_left - (position.x - radii.w) * velocity;
    } else {
      velocity = is_left ? sides.w : sides.y;
      t = is_left ? top_left - (position.y - radii.x) * velocity
                  : right + (position.y - radii.y) * velocity;
    }
  }
  period /= max(1.0, floor(period));

  // Distance to the middle of the nearest dash
  float centered = abs(mod(t + (period - dash_length) / 2.0, period) - period / 2.0);
  return saturate(0.5 - (centered - dash_length / 2.0) / velocity);
}
#endif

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
#ifdef DASHED
    border_color.a *= border_dash(quad, gl_FragCoord.xy - quad.bounds.xy, center_to_point,
                                  corner_center_to_point, corner_radius, border);
#endif
    border_color.a *= saturate(antialias_threshold - inner_sdf);
    color = over(color, border_color);
  }
  color.a *= saturate(antialias_threshold - outer_sdf);
  result = color;
}
