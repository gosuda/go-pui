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

// Returns the slower of the dash velocities of the two sides of a corner, which
// has the larger dashes. The velocity of a side without a border is 0.
float corner_dash_velocity(float a, float b) {
  return a == 0.0 ? b : b == 0.0 ? a : min(a, b);
}

// Returns how much of the border to draw at a point. Positions along the border
// are in dash periods: a dash of two border widths and a gap of one. A velocity
// is the number of periods per pixel.
float border_dash(Quad quad, float2 position, float2 center_to_point,
                  float2 corner_center_to_point, float corner_radius, float2 border) {
  const float dash_length = 2.0 / 3.0;
  float2 size = quad.bounds.zw;
  float4 radii = quad.corner_radii;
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
    float4 widths = quad.border_widths;
    float4 sides = float4(
        widths.x == 0.0 ? 0.0 : 1.0 / (3.0 * widths.x),
        widths.y == 0.0 ? 0.0 : 1.0 / (3.0 * widths.y),
        widths.z == 0.0 ? 0.0 : 1.0 / (3.0 * widths.z),
        widths.w == 0.0 ? 0.0 : 1.0 / (3.0 * widths.w));
    float4 corners = float4(
        corner_dash_velocity(sides.x, sides.w), corner_dash_velocity(sides.x, sides.y),
        corner_dash_velocity(sides.z, sides.y), corner_dash_velocity(sides.z, sides.w));
    float4 side_lengths = (size.xyxy - radii.xyzw - radii.yzwx) * sides;
    float4 corner_lengths = radii * (M_PI_F / 2.0) * corners;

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
      float along = atan2(corner_center_to_point.y, corner_center_to_point.x) *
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
  float centered = abs(fmod(t + (period - dash_length) / 2.0, period) - period / 2.0);
  return saturate(0.5 - (centered - dash_length / 2.0) / velocity);
}

float4 quad_color(Quad quad, float2 position, bool dashed) {
  float2 half_size = quad.bounds.zw / 2.0;
  float2 center_to_point = position - quad.bounds.xy - half_size;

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
    if (dashed) {
      border_color.a *= border_dash(quad, position - quad.bounds.xy, center_to_point,
                                    corner_center_to_point, corner_radius, border);
    }
    border_color.a *= saturate(antialias_threshold - inner_sdf);
    color = over(color, border_color);
  }
  color.a *= saturate(antialias_threshold - outer_sdf);
  return color;
}

fragment float4 quad_fragment(QuadFragmentInput input [[stage_in]],
                              constant Quad *quads [[buffer(0)]]) {
  return quad_color(quads[input.quad_id], input.position.xy, false);
}

fragment float4 dashed_quad_fragment(QuadFragmentInput input [[stage_in]],
                                     constant Quad *quads [[buffer(0)]]) {
  return quad_color(quads[input.quad_id], input.position.xy, true);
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

struct InsetShadow {
  float4 bounds;
  float4 corner_radii;
  float4 hole;
  float4 hole_radii;
  float4 color;
  float4 content_mask;
  float4 blur_radius; // only x is used
};

vertex ShadowFragmentInput inset_shadow_vertex(uint vertex_id [[vertex_id]],
                                               uint shadow_id [[instance_id]],
                                               constant InsetShadow *shadows [[buffer(0)]],
                                               constant float2 &viewport_size [[buffer(1)]]) {
  InsetShadow shadow = shadows[shadow_id];
  float2 position = clipped_vertex(vertex_id, shadow.bounds, shadow.content_mask);
  PreparedBlurredRoundedRect blur = prepare_blurred_rounded_rect(
      shadow.hole.zw, shadow.hole_radii, shadow.blur_radius.x);
  return ShadowFragmentInput{to_device_position(position, viewport_size),
                             shadow_id, blur.shape, blur.r1, blur.exponent, blur.scale};
}

fragment float4 inset_shadow_fragment(ShadowFragmentInput input [[stage_in]],
                                      constant InsetShadow *shadows [[buffer(0)]]) {
  InsetShadow shadow = shadows[input.shadow_id];
  float2 center_to_point = input.position.xy - shadow.bounds.xy - shadow.bounds.zw / 2.;
  float inside = saturate(0.5 - quad_sdf(center_to_point, shadow.bounds.zw, shadow.corner_radii));
  float2 hole_to_point = input.position.xy - shadow.hole.xy - shadow.hole.zw / 2.;
  float alpha;
  if (shadow.blur_radius.x == 0.) {
    // Subtracting leaves nothing at the corners if the hole covers the shape.
    alpha = max(inside - saturate(0.5 - quad_sdf(hole_to_point, shadow.hole.zw, shadow.hole_radii)), 0.);
  } else {
    alpha = inside * saturate(1. - blurred_rounded_rect(hole_to_point,
        PreparedBlurredRoundedRect{input.blur_shape, input.blur_r1, input.blur_exponent, input.blur_scale}));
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

struct Gradient {
  float4 bounds;
  float4 corner_radii;
  float4 from;
  float4 to;
  float4 content_mask;
  float4 line; // axis, offset, and 1 to mix in Oklab
};

struct GradientFragmentInput {
  float4 position [[position]];
  uint gradient_id [[flat]];
};

vertex GradientFragmentInput gradient_vertex(uint vertex_id [[vertex_id]],
                                             uint gradient_id [[instance_id]],
                                             constant Gradient *gradients [[buffer(0)]],
                                             constant float2 &viewport_size [[buffer(1)]]) {
  float2 position = clipped_vertex(vertex_id, gradients[gradient_id].bounds, gradients[gradient_id].content_mask);
  return GradientFragmentInput{to_device_position(position, viewport_size), gradient_id};
}

// Converts an Oklab color to sRGB.
// Reference: https://bottosson.github.io/posts/oklab/#converting-from-linear-srgb-to-oklab
float3 oklab_to_srgb(float3 color) {
  float l = color.x + 0.3963377774 * color.y + 0.2158037573 * color.z;
  float m = color.x - 0.1055613458 * color.y - 0.0638541728 * color.z;
  float s = color.x - 0.0894841775 * color.y - 1.2914855480 * color.z;
  l = l * l * l;
  m = m * m * m;
  s = s * s * s;
  float3 linear_rgb = float3(
      4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
      -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
      -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s);
  return pow(max(linear_rgb, float3(0.)), float3(1. / 2.2));
}

// Ordered (Bayer 4x4) dither threshold between -1 and 1.
float dither_offset(uint2 position) {
  uint2 cell = position & uint2(3u);
  uint z = cell.x ^ cell.y;
  uint threshold = ((z & 1u) << 3) | ((cell.y & 1u) << 2) | (z & 2u) | ((cell.y & 2u) >> 1);
  return (float(threshold) + 0.5) / 8. - 1.;
}

fragment float4 gradient_fragment(GradientFragmentInput input [[stage_in]],
                                  constant Gradient *gradients [[buffer(0)]]) {
  Gradient gradient = gradients[input.gradient_id];
  float2 point = input.position.xy - gradient.bounds.xy;
  float share = saturate(dot(point, gradient.line.xy) + gradient.line.z);
  float4 color = mix(gradient.from, gradient.to, share);
  color.rgb /= max(color.a, 1e-6);
  if (gradient.line.w != 0.) {
    color.rgb = oklab_to_srgb(color.rgb);
  }
  // Dither to hide bands. Opaque and transparent colors keep their alpha.
  float dither = dither_offset(uint2(input.position.xy)) * 0.5;
  color.rgb = saturate(color.rgb + dither / 255.);
  color.a += dither * min(1. / 255., min(color.a, 1. - color.a));
  float distance = quad_sdf(point - gradient.bounds.zw / 2., gradient.bounds.zw, gradient.corner_radii);
  color.a *= saturate(0.5 - distance);
  return color;
}
