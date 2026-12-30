// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

#include <metal_stdlib>

using namespace metal;

// These match the structs in internal/scene.
struct Quad {
  float4 bounds;        // x, y, width, height
  float4 corner_radii;  // top left, top right, bottom right, bottom left
  float4 border_widths; // top, right, bottom, left
  float4 background;
  float4 border_color;
  float4 content_mask;
};

struct Shadow {
  float4 bounds;
  float4 corner_radii;
  float4 color;
  float4 content_mask;
  float4 blur_radius; // only x is used
};

float2 unit_vertex(uint vertex_id) {
  return float2(float(vertex_id & 1u), 0.5 * float(vertex_id & 2u));
}

float4 to_device_position(float2 position, float2 viewport_size) {
  return float4(position / viewport_size * float2(2., -2.) + float2(-1., 1.), 0., 1.);
}

// Returns a corner of the part of bounds that is inside mask.
float2 clipped_vertex(uint vertex_id, float4 bounds, float4 mask) {
  float2 origin = max(bounds.xy, mask.xy);
  float2 corner = min(bounds.xy + bounds.zw, mask.xy + mask.zw);
  return origin + unit_vertex(vertex_id) * max(corner - origin, 0.);
}

// Selects the corner value based on the quadrant.
float pick_corner(float2 center_to_point, float4 corners) {
  if (center_to_point.x < 0.) {
    return center_to_point.y < 0. ? corners.x : corners.w;
  }
  return center_to_point.y < 0. ? corners.y : corners.z;
}

// Signed distance to a rounded corner's quad: negative inside, positive outside.
float quad_sdf_impl(float2 corner_center_to_point, float corner_radius) {
  if (corner_radius == 0.0) {
    return max(corner_center_to_point.x, corner_center_to_point.y);
  }
  return length(max(float2(0.0), corner_center_to_point)) +
         min(0.0, max(corner_center_to_point.x, corner_center_to_point.y)) -
         corner_radius;
}

float quad_sdf(float2 center_to_point, float2 size, float4 corner_radii) {
  float corner_radius = pick_corner(center_to_point, corner_radii);
  return quad_sdf_impl(fabs(center_to_point) - size / 2.0 + corner_radius, corner_radius);
}

// This approximates distance to the nearest point to a quarter ellipse in a way
// that is sufficient for anti-aliasing when the ellipse is not very eccentric.
// The components of `point` are expected to be positive.
//
// Negative on the outside and positive on the inside.
float quarter_ellipse_sdf(float2 point, float2 radii) {
  float unit_circle_sdf = length(point / radii) - 1.0;
  return unit_circle_sdf * (radii.x + radii.y) * -0.5;
}

float4 over(float4 below, float4 above) {
  float alpha = above.a + below.a * (1.0 - above.a);
  float3 premultiplied = above.rgb * above.a + below.rgb * below.a * (1.0 - above.a);
  return float4(premultiplied / (alpha == 0.0 ? 1.0 : alpha), alpha);
}

struct QuadFragmentInput {
  float4 position [[position]];
  uint quad_id [[flat]];
};

vertex QuadFragmentInput quad_vertex(uint vertex_id [[vertex_id]],
                                     uint quad_id [[instance_id]],
                                     constant Quad *quads [[buffer(0)]],
                                     constant float2 &viewport_size [[buffer(1)]]) {
  float2 position = clipped_vertex(vertex_id, quads[quad_id].bounds, quads[quad_id].content_mask);
  return QuadFragmentInput{to_device_position(position, viewport_size), quad_id};
}

fragment float4 quad_fragment(QuadFragmentInput input [[stage_in]],
                              constant Quad *quads [[buffer(0)]]) {
  Quad quad = quads[input.quad_id];
  float2 half_size = quad.bounds.zw / 2.0;
  float2 center_to_point = input.position.xy - quad.bounds.xy - half_size;

  // Signed distance field threshold for inclusion of pixels. 0.5 is the
  // minimum distance between the center of the pixel and the edge.
  const float antialias_threshold = 0.5;

  float corner_radius = pick_corner(center_to_point, quad.corner_radii);

  // Width of the nearest borders
  float2 border = float2(
      center_to_point.x < 0.0 ? quad.border_widths.w : quad.border_widths.y,
      center_to_point.y < 0.0 ? quad.border_widths.x : quad.border_widths.z);

  // 0-width borders are reduced so that `inner_sdf >= antialias_threshold`.
  // The purpose of this is to not draw antialiasing pixels in this case.
  float2 reduced_border = float2(
      border.x == 0.0 ? -antialias_threshold : border.x,
      border.y == 0.0 ? -antialias_threshold : border.y);

  // Vector from the corner of the quad bounds to the point, after mirroring
  // the point into the bottom right quadrant. Both components are <= 0.
  float2 corner_to_point = fabs(center_to_point) - half_size;

  // Vector from the point to the center of the rounded corner's circle, also
  // mirrored into bottom right quadrant.
  float2 corner_center_to_point = corner_to_point + corner_radius;

  // Vector from straight border inner corner to point.
  float2 inner_corner_to_point = corner_to_point + reduced_border;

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
    float2 ellipse_radii = max(float2(0.0), float2(corner_radius) - reduced_border);
    inner_sdf = quarter_ellipse_sdf(corner_center_to_point, ellipse_radii);
  }

  float4 color = quad.background;
  if (max(inner_sdf, outer_sdf) < antialias_threshold) {
    float4 border_color = quad.border_color;
    border_color.a *= saturate(antialias_threshold - inner_sdf);
    color = over(color, border_color);
  }
  color.a *= saturate(antialias_threshold - outer_sdf);
  return color;
}

struct PreparedBlurredRoundedRect {
  float4 shape;
  float4 r1;
  float4 exponent;
  float4 scale;
};

struct ShadowFragmentInput {
  float4 position [[position]];
  uint shadow_id [[flat]];
  float4 blur_shape [[flat]];
  float4 blur_r1 [[flat]];
  float4 blur_exponent [[flat]];
  float4 blur_scale [[flat]];
};

float erf7(float x) {
  x = clamp(x, -10., 10.) * (2. / sqrt(M_PI_F));
  float xx = x * x;
  x = x + (0.24295 + (0.03395 + 0.0104 * xx) * xx) * (x * xx);
  return x / sqrt(1. + x * x);
}

// Raph Levien's blurred rounded rectangle approximation, whose blur s is sigma * sqrt(2):
// https://raphlinus.github.io/graphics/2020/04/21/blurred-rounded-rects.html
PreparedBlurredRoundedRect prepare_blurred_rounded_rect(float2 size, float4 radii, float sigma) {
  float s = max(sigma * sqrt(2.), 1e-6);
  float s_inv = 1. / s;
  float min_edge = min(size.x, size.y);
  float r_max = 0.5 * min_edge;
  float4 r0 = min(sqrt(radii * radii + 1.15 * 1.15 * s * s), r_max);
  float4 r1 = min(sqrt(radii * radii + 4. * s * s), r_max);

  float2 half_extent = 0.5 * s_inv * size;
  float delta = 1.25 * s * (exp(-half_extent.x * half_extent.x) - exp(-half_extent.y * half_extent.y));
  float2 adjusted_size = float2(size.x + min(delta, 0.), size.y - max(delta, 0.));
  float4 peak = s_inv * 0.5 * (max(adjusted_size.x, adjusted_size.y) - 0.5 * radii);

  PreparedBlurredRoundedRect output;
  output.shape = float4(0.5 * adjusted_size, s_inv, min_edge);
  output.r1 = r1;
  output.exponent = 2. * r1 / r0;
  output.scale = 0.5 * float4(erf7(peak.x), erf7(peak.y), erf7(peak.z), erf7(peak.w));
  return output;
}

float blurred_rounded_rect(float2 center_to_point, PreparedBlurredRoundedRect prepared) {
  float r1 = pick_corner(center_to_point, prepared.r1);
  float exponent = pick_corner(center_to_point, prepared.exponent);
  float scale = pick_corner(center_to_point, prepared.scale);
  float s_inv = prepared.shape.z;
  float min_edge = prepared.shape.w;

  float2 p0 = abs(center_to_point) - (prepared.shape.xy - r1);
  float2 p1 = max(p0, 0.);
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

vertex ShadowFragmentInput shadow_vertex(uint vertex_id [[vertex_id]],
                                         uint shadow_id [[instance_id]],
                                         constant Shadow *shadows [[buffer(0)]],
                                         constant float2 &viewport_size [[buffer(1)]]) {
  Shadow shadow = shadows[shadow_id];
  // Leave room for the tail of the blur.
  float margin = 3. * shadow.blur_radius.x;
  float4 blurred = float4(shadow.bounds.xy - margin, shadow.bounds.zw + 2. * margin);
  float2 position = clipped_vertex(vertex_id, blurred, shadow.content_mask);
  PreparedBlurredRoundedRect blur = prepare_blurred_rounded_rect(
      shadow.bounds.zw, shadow.corner_radii, shadow.blur_radius.x);
  return ShadowFragmentInput{to_device_position(position, viewport_size),
                             shadow_id, blur.shape, blur.r1, blur.exponent, blur.scale};
}

fragment float4 shadow_fragment(ShadowFragmentInput input [[stage_in]],
                                constant Shadow *shadows [[buffer(0)]]) {
  Shadow shadow = shadows[input.shadow_id];
  float2 center_to_point = input.position.xy - shadow.bounds.xy - shadow.bounds.zw / 2.;
  float alpha;
  if (shadow.blur_radius.x == 0.) {
    alpha = saturate(0.5 - quad_sdf(center_to_point, shadow.bounds.zw, shadow.corner_radii));
  } else {
    alpha = blurred_rounded_rect(center_to_point,
        PreparedBlurredRoundedRect{input.blur_shape, input.blur_r1, input.blur_exponent, input.blur_scale});
  }
  return float4(shadow.color.rgb, shadow.color.a * alpha);
}

struct Glyph {
  float4 bounds;
  float4 content_mask;
  float4 tile;
  float4 color;
};

struct GlyphFragmentInput {
  float4 position [[position]];
  uint glyph_id [[flat]];
};

vertex GlyphFragmentInput glyph_vertex(uint vertex_id [[vertex_id]],
                                       uint glyph_id [[instance_id]],
                                       constant Glyph *glyphs [[buffer(0)]],
                                       constant float2 &viewport_size [[buffer(1)]]) {
  float2 position = clipped_vertex(vertex_id, glyphs[glyph_id].bounds, glyphs[glyph_id].content_mask);
  return GlyphFragmentInput{to_device_position(position, viewport_size), glyph_id};
}

// Glyphs are drawn at the size of their image, so no filtering is needed.
float4 read_tile(Glyph glyph, float2 position, texture2d<float> page) {
  return page.read(uint2(position - glyph.bounds.xy + glyph.tile.xy));
}

fragment float4 glyph_fragment(GlyphFragmentInput input [[stage_in]],
                               constant Glyph *glyphs [[buffer(0)]],
                               texture2d<float> page [[texture(0)]]) {
  Glyph glyph = glyphs[input.glyph_id];
  float4 color = glyph.color;
  color.a *= read_tile(glyph, input.position.xy, page).r;
  return color;
}

fragment float4 color_glyph_fragment(GlyphFragmentInput input [[stage_in]],
                                     constant Glyph *glyphs [[buffer(0)]],
                                     texture2d<float> page [[texture(0)]]) {
  Glyph glyph = glyphs[input.glyph_id];
  float4 color = read_tile(glyph, input.position.xy, page);
  color.a *= glyph.color.a;
  return color;
}

struct Image {
  float4 bounds;
  float4 corner_radii;
  float4 content_mask;
  float4 source;
  float4 opacity; // only x is used
};

struct ImageFragmentInput {
  float4 position [[position]];
  uint image_id [[flat]];
};

vertex ImageFragmentInput image_vertex(uint vertex_id [[vertex_id]],
                                       uint image_id [[instance_id]],
                                       constant Image *images [[buffer(0)]],
                                       constant float2 &viewport_size [[buffer(1)]]) {
  float2 position = clipped_vertex(vertex_id, images[image_id].bounds, images[image_id].content_mask);
  return ImageFragmentInput{to_device_position(position, viewport_size), image_id};
}

fragment float4 image_fragment(ImageFragmentInput input [[stage_in]],
                               constant Image *images [[buffer(0)]],
                               texture2d<float> picture [[texture(0)]]) {
  constexpr sampler smooth_sampler(filter::linear, mip_filter::linear);
  Image image = images[input.image_id];
  float2 point = input.position.xy - image.bounds.xy;
  float4 color = picture.sample(smooth_sampler, image.source.xy + point / image.bounds.zw * image.source.zw);
  // Filtering needs premultiplied colors, and blending straight ones.
  color.rgb /= max(color.a, 1e-6);
  float distance = quad_sdf(point - image.bounds.zw / 2., image.bounds.zw, image.corner_radii);
  color.a *= image.opacity.x * saturate(0.5 - distance);
  return color;
}

struct Wave {
  float4 bounds;
  float4 color;
  float4 content_mask;
  float4 thickness; // only x is used
};

struct WaveFragmentInput {
  float4 position [[position]];
  uint wave_id [[flat]];
};

vertex WaveFragmentInput wave_vertex(uint vertex_id [[vertex_id]],
                                     uint wave_id [[instance_id]],
                                     constant Wave *waves [[buffer(0)]],
                                     constant float2 &viewport_size [[buffer(1)]]) {
  float2 position = clipped_vertex(vertex_id, waves[wave_id].bounds, waves[wave_id].content_mask);
  return WaveFragmentInput{to_device_position(position, viewport_size), wave_id};
}

fragment float4 wave_fragment(WaveFragmentInput input [[stage_in]],
                              constant Wave *waves [[buffer(0)]]) {
  Wave wave = waves[input.wave_id];
  // The height has room for the wave and its thickness. A period is three heights long.
  float height = wave.bounds.w;
  float frequency = 2. * M_PI_F / (3. * height);
  float amplitude = 0.8 / 3. * height;
  float2 point = input.position.xy - wave.bounds.xy;
  float sine = sin(point.x * frequency) * amplitude;
  float slope = cos(point.x * frequency) * amplitude * frequency;
  float distance = (point.y - height / 2. - sine) / sqrt(1. + slope * slope);
  float alpha = saturate(0.5 + wave.thickness.x / 2. - abs(distance));
  return float4(wave.color.rgb, wave.color.a * alpha);
}
