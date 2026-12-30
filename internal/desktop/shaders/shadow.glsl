// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

// This matches the struct in internal/scene.
struct Shadow {
  vec4 bounds;
  vec4 corner_radii;
  vec4 color;
  vec4 content_mask;
  vec4 blur_radius; // only x is used
};

struct PreparedBlurredRoundedRect {
  vec4 shape;
  vec4 r1;
  vec4 exponent;
  vec4 scale;
};

float erf7(float x) {
  x = clamp(x, -10., 10.) * (2. / sqrt(3.14159265358979));
  float xx = x * x;
  x = x + (0.24295 + (0.03395 + 0.0104 * xx) * xx) * (x * xx);
  return x / sqrt(1. + x * x);
}

// Raph Levien's blurred rounded rectangle approximation, whose blur s is sigma * sqrt(2):
// https://raphlinus.github.io/graphics/2020/04/21/blurred-rounded-rects.html
PreparedBlurredRoundedRect prepare_blurred_rounded_rect(vec2 size, vec4 radii, float sigma) {
  float s = max(sigma * sqrt(2.), 1e-6);
  float s_inv = 1. / s;
  float min_edge = min(size.x, size.y);
  float r_max = 0.5 * min_edge;
  vec4 r0 = min(sqrt(radii * radii + 1.15 * 1.15 * s * s), r_max);
  vec4 r1 = min(sqrt(radii * radii + 4. * s * s), r_max);

  vec2 half_extent = 0.5 * s_inv * size;
  float delta = 1.25 * s * (exp(-half_extent.x * half_extent.x) - exp(-half_extent.y * half_extent.y));
  vec2 adjusted_size = vec2(size.x + min(delta, 0.), size.y - max(delta, 0.));
  vec4 peak = s_inv * 0.5 * (max(adjusted_size.x, adjusted_size.y) - 0.5 * radii);

  PreparedBlurredRoundedRect prepared;
  prepared.shape = vec4(0.5 * adjusted_size, s_inv, min_edge);
  prepared.r1 = r1;
  prepared.exponent = 2. * r1 / r0;
  prepared.scale = 0.5 * vec4(erf7(peak.x), erf7(peak.y), erf7(peak.z), erf7(peak.w));
  return prepared;
}

float blurred_rounded_rect(vec2 center_to_point, PreparedBlurredRoundedRect prepared) {
  float r1 = pick_corner(center_to_point, prepared.r1);
  float exponent = pick_corner(center_to_point, prepared.exponent);
  float scale = pick_corner(center_to_point, prepared.scale);
  float s_inv = prepared.shape.z;
  float min_edge = prepared.shape.w;

  vec2 p0 = abs(center_to_point) - (prepared.shape.xy - r1);
  vec2 p1 = max(p0, 0.);
  float d_pos;
  if (p1.x > 0. && p1.y > 0.) {
    d_pos = pow(pow(p1.x, exponent) + pow(p1.y, exponent), 1. / exponent);
  } else {
    d_pos = p1.x + p1.y;
  }

  float d_neg = min(max(p0.x, p0.y), 0.);
  float d = d_pos + d_neg - r1;
  return scale * (erf7(s_inv * (min_edge + d)) - erf7(s_inv * d));
}
