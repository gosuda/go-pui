// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

#version 450
#extension GL_GOOGLE_include_directive : require

#include "common.glsl"
#include "wave.glsl"

layout(std430, set = 2, binding = 0) readonly buffer Waves { Wave waves[]; };

layout(location = 0) flat in int wave_id;
layout(location = 0) out vec4 result;

void main() {
  Wave wave = waves[wave_id];
  // The height has room for the wave and its thickness. A period is three heights long.
  float height = wave.bounds.w;
  float frequency = 2. * 3.14159265358979 / (3. * height);
  float amplitude = 0.8 / 3. * height;
  vec2 point = gl_FragCoord.xy - wave.bounds.xy;
  float sine = sin(point.x * frequency) * amplitude;
  float slope = cos(point.x * frequency) * amplitude * frequency;
  float distance = (point.y - height / 2. - sine) / sqrt(1. + slope * slope);
  float alpha = saturate(0.5 + wave.thickness.x / 2. - abs(distance));
  result = vec4(wave.color.rgb, wave.color.a * alpha);
}
