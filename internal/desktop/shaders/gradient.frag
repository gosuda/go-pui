// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

#version 450
#extension GL_GOOGLE_include_directive : require

#include "common.glsl"
#include "gradient.glsl"

layout(std430, set = 2, binding = 0) readonly buffer Gradients { Gradient gradients[]; };

layout(location = 0) flat in int gradient_id;
layout(location = 0) out vec4 result;

// Converts an Oklab color to sRGB.
// Reference: https://bottosson.github.io/posts/oklab/#converting-from-linear-srgb-to-oklab
vec3 oklab_to_srgb(vec3 color) {
  float l = color.x + 0.3963377774 * color.y + 0.2158037573 * color.z;
  float m = color.x - 0.1055613458 * color.y - 0.0638541728 * color.z;
  float s = color.x - 0.0894841775 * color.y - 1.2914855480 * color.z;
  l = l * l * l;
  m = m * m * m;
  s = s * s * s;
  vec3 linear_rgb = vec3(
      4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
      -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
      -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s);
  return pow(max(linear_rgb, vec3(0.)), vec3(1. / 2.2));
}

// Ordered (Bayer 4x4) dither threshold between -1 and 1.
float dither_offset(uvec2 position) {
  uvec2 cell = position & uvec2(3u);
  uint z = cell.x ^ cell.y;
  uint threshold = ((z & 1u) << 3) | ((cell.y & 1u) << 2) | (z & 2u) | ((cell.y & 2u) >> 1);
  return (float(threshold) + 0.5) / 8. - 1.;
}

void main() {
  Gradient gradient = gradients[gradient_id];
  vec2 point = gl_FragCoord.xy - gradient.bounds.xy;
  float share = saturate(dot(point, gradient.line.xy) + gradient.line.z);
  vec4 color = mix(gradient.from, gradient.to, share);
  color.rgb /= max(color.a, 1e-6);
  if (gradient.line.w != 0.) {
    color.rgb = oklab_to_srgb(color.rgb);
  }
  // Dither to hide bands. Opaque and transparent colors keep their alpha.
  float dither = dither_offset(uvec2(gl_FragCoord.xy)) * 0.5;
  color.rgb = clamp(color.rgb + dither / 255., 0., 1.);
  color.a += dither * min(1. / 255., min(color.a, 1. - color.a));
  float distance = quad_sdf(point - gradient.bounds.zw / 2., gradient.bounds.zw, gradient.corner_radii);
  color.a *= saturate(0.5 - distance);
  result = color;
}
