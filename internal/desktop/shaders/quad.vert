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

layout(std430, set = 0, binding = 0) readonly buffer Quads { Quad quads[]; };
layout(set = 1, binding = 0) uniform Viewport { vec2 viewport_size; int first_instance; };

layout(location = 0) flat out int quad_id;

void main() {
  Quad quad = quads[first_instance + gl_InstanceIndex];
  quad_id = first_instance + gl_InstanceIndex;
  gl_Position = to_device_position(clipped_vertex(gl_VertexIndex, quad.bounds, quad.content_mask), viewport_size);
}
