// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

#version 450
#extension GL_GOOGLE_include_directive : require

#include "common.glsl"
#include "image.glsl"

layout(set = 2, binding = 0) uniform sampler2D picture;
layout(std430, set = 2, binding = 1) readonly buffer Images { Image images[]; };

layout(location = 0) flat in int image_id;
layout(location = 0) out vec4 result;

void main() {
  Image image = images[image_id];
  vec2 point = gl_FragCoord.xy - image.bounds.xy;
  // The level is not left to the GPU, which compares neighboring pixels: those
  // outside of the triangle may not be able to read the buffer.
  vec2 texels = image.source.zw * vec2(textureSize(picture, 0)) / image.bounds.zw;
  float level = log2(max(max(texels.x, texels.y), 1.));
  vec4 color = textureLod(picture, image.source.xy + point / image.bounds.zw * image.source.zw, level);
  // Filtering needs premultiplied colors, and blending straight ones.
  color.rgb /= max(color.a, 1e-6);
  float distance = quad_sdf(point - image.bounds.zw / 2., image.bounds.zw, image.corner_radii);
  color.a *= image.opacity.x * saturate(0.5 - distance);
  result = color;
}
