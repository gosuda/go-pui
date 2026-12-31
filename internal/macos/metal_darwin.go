// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/metal_renderer.rs

package macos

import (
	_ "embed"
	"errors"
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/scene"
)

const (
	pixelFormatBGRA8Unorm = 80

	blendOne                 = 1
	blendSourceAlpha         = 4
	blendOneMinusSourceAlpha = 5

	loadActionClear  = 2
	storeActionStore = 1

	primitiveTriangleStrip = 4
)

//go:embed shaders.metal
var shaderSource string

type clearColor struct{ R, G, B, A float64 }

type renderer struct {
	device, queue objc.ID
	pipelines     [9]objc.ID // by scene.Kind
	atlas         *atlas
	textures      textures
}

func newRenderer() (*renderer, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
	if err != nil {
		return nil, fmt.Errorf("load Metal: %w", err)
	}
	var createDevice func() objc.ID
	purego.RegisterLibFunc(&createDevice, lib, "MTLCreateSystemDefaultDevice")

	r := &renderer{device: createDevice()}
	if r.device == 0 {
		return nil, errors.New("no Metal device is available")
	}
	r.queue = r.device.Send(sel("newCommandQueue"))
	if r.queue == 0 {
		return nil, errors.New("Metal could not create a command queue")
	}

	var nsErr objc.ID
	library := r.device.Send(sel("newLibraryWithSource:options:error:"), nsString(shaderSource), objc.ID(0), unsafe.Pointer(&nsErr))
	if library == 0 {
		return nil, fmt.Errorf("compile shaders: %s", errorText(nsErr))
	}
	defer library.Send(sel("release"))
	for kind, functions := range [...][2]string{
		scene.Quads:        {"quad_vertex", "quad_fragment"},
		scene.Shadows:      {"shadow_vertex", "shadow_fragment"},
		scene.Glyphs:       {"glyph_vertex", "glyph_fragment"},
		scene.ColorGlyphs:  {"glyph_vertex", "color_glyph_fragment"},
		scene.Images:       {"image_vertex", "image_fragment"},
		scene.Waves:        {"wave_vertex", "wave_fragment"},
		scene.DashedQuads:  {"quad_vertex", "dashed_quad_fragment"},
		scene.Gradients:    {"gradient_vertex", "gradient_fragment"},
		scene.InsetShadows: {"inset_shadow_vertex", "inset_shadow_fragment"},
	} {
		if r.pipelines[kind], err = r.newPipeline(library, functions[0], functions[1]); err != nil {
			return nil, err
		}
	}
	r.atlas = newAtlas(r.device)
	r.textures = textures{}
	return r, nil
}

func (r *renderer) newPipeline(library objc.ID, vertexName, fragmentName string) (objc.ID, error) {
	vertex := library.Send(sel("newFunctionWithName:"), nsString(vertexName))
	defer vertex.Send(sel("release"))
	fragment := library.Send(sel("newFunctionWithName:"), nsString(fragmentName))
	defer fragment.Send(sel("release"))
	descriptor := class("MTLRenderPipelineDescriptor").Send(sel("new"))
	defer descriptor.Send(sel("release"))
	descriptor.Send(sel("setVertexFunction:"), vertex)
	descriptor.Send(sel("setFragmentFunction:"), fragment)

	color := descriptor.Send(sel("colorAttachments")).Send(sel("objectAtIndexedSubscript:"), uint(0))
	color.Send(sel("setPixelFormat:"), uint(pixelFormatBGRA8Unorm))
	color.Send(sel("setBlendingEnabled:"), true)
	color.Send(sel("setSourceRGBBlendFactor:"), uint(blendSourceAlpha))
	color.Send(sel("setSourceAlphaBlendFactor:"), uint(blendOne))
	color.Send(sel("setDestinationRGBBlendFactor:"), uint(blendOneMinusSourceAlpha))
	color.Send(sel("setDestinationAlphaBlendFactor:"), uint(blendOneMinusSourceAlpha))

	var nsErr objc.ID
	pipeline := r.device.Send(sel("newRenderPipelineStateWithDescriptor:error:"), descriptor, unsafe.Pointer(&nsErr))
	if pipeline == 0 {
		return 0, fmt.Errorf("create %s pipeline: %s", fragmentName, errorText(nsErr))
	}
	return pipeline, nil
}

// draw presents s on layer as part of the current Core Animation transaction,
// so the frame and a window resize appear together.
func (r *renderer) draw(layer objc.ID, s *scene.Scene) error {
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))

	drawable := layer.Send(sel("nextDrawable"))
	if drawable == 0 {
		return errors.New("no drawable is available")
	}
	commands, err := r.encode(drawable.Send(sel("texture")), !objc.Send[bool](layer, sel("isOpaque")), s)
	if err != nil {
		return err
	}
	commands.Send(sel("commit"))
	commands.Send(sel("waitUntilScheduled"))
	drawable.Send(sel("present"))
	return nil
}

// encode records s into a new autoreleased command buffer that targets texture.
// The texture starts out black, or transparent and then gets premultiplied
// colors.
func (r *renderer) encode(texture objc.ID, transparent bool, s *scene.Scene) (objc.ID, error) {
	quads, err := newInstanceBuffer(r.device, s.Quads)
	if err != nil {
		return 0, err
	}
	// The command buffer keeps the instance buffers alive until it completes.
	defer quads.Send(sel("release"))
	shadows, err := newInstanceBuffer(r.device, s.Shadows)
	if err != nil {
		return 0, err
	}
	defer shadows.Send(sel("release"))
	glyphs, err := newInstanceBuffer(r.device, s.Glyphs)
	if err != nil {
		return 0, err
	}
	defer glyphs.Send(sel("release"))
	images, err := newInstanceBuffer(r.device, s.Images)
	if err != nil {
		return 0, err
	}
	defer images.Send(sel("release"))
	waves, err := newInstanceBuffer(r.device, s.Waves)
	if err != nil {
		return 0, err
	}
	defer waves.Send(sel("release"))
	gradients, err := newInstanceBuffer(r.device, s.Gradients)
	if err != nil {
		return 0, err
	}
	defer gradients.Send(sel("release"))
	insetShadows, err := newInstanceBuffer(r.device, s.InsetShadows)
	if err != nil {
		return 0, err
	}
	defer insetShadows.Send(sel("release"))

	pass := class("MTLRenderPassDescriptor").Send(sel("renderPassDescriptor"))
	color := pass.Send(sel("colorAttachments")).Send(sel("objectAtIndexedSubscript:"), uint(0))
	color.Send(sel("setTexture:"), texture)
	color.Send(sel("setLoadAction:"), uint(loadActionClear))
	color.Send(sel("setStoreAction:"), uint(storeActionStore))
	background := clearColor{A: 1}
	if transparent {
		background.A = 0
	}
	color.Send(sel("setClearColor:"), background)

	commands := r.queue.Send(sel("commandBuffer"))
	encoder := commands.Send(sel("renderCommandEncoderWithDescriptor:"), pass)
	if encoder == 0 {
		return 0, errors.New("Metal could not create a render encoder")
	}
	viewport := [2]float32{
		float32(objc.Send[uint](texture, sel("width"))),
		float32(objc.Send[uint](texture, sel("height"))),
	}
	encoder.Send(sel("setVertexBytes:length:atIndex:"), unsafe.Pointer(&viewport), uint(unsafe.Sizeof(viewport)), uint(1))
	for _, batch := range s.Batches {
		instances := quads
		switch batch.Kind {
		case scene.Shadows:
			instances = shadows
		case scene.Waves:
			instances = waves
		case scene.Gradients:
			instances = gradients
		case scene.InsetShadows:
			instances = insetShadows
		case scene.Glyphs, scene.ColorGlyphs:
			instances = glyphs
			page := r.atlas.pages[batch.Kind == scene.ColorGlyphs][batch.Page]
			encoder.Send(sel("setFragmentTexture:atIndex:"), page.texture, uint(0))
		case scene.Images:
			instances = images
			texture := r.texture(s.Textures[batch.Page])
			if texture == 0 {
				continue
			}
			encoder.Send(sel("setFragmentTexture:atIndex:"), texture, uint(0))
		}
		encoder.Send(sel("setRenderPipelineState:"), r.pipelines[batch.Kind])
		encoder.Send(sel("setVertexBuffer:offset:atIndex:"), instances, uint(0), uint(0))
		encoder.Send(sel("setFragmentBuffer:offset:atIndex:"), instances, uint(0), uint(0))
		encoder.Send(sel("drawPrimitives:vertexStart:vertexCount:instanceCount:baseInstance:"),
			uint(primitiveTriangleStrip), uint(0), uint(4), uint(batch.Count), uint(batch.Start))
	}
	encoder.Send(sel("endEncoding"))
	return commands, nil
}

// newInstanceBuffer copies values to the GPU. It returns zero, which
// Objective-C accepts as a no-op receiver, when there are none.
func newInstanceBuffer[T any](device objc.ID, values []T) (objc.ID, error) {
	if len(values) == 0 {
		return 0, nil
	}
	length := uint(len(values)) * uint(unsafe.Sizeof(values[0]))
	buffer := device.Send(sel("newBufferWithBytes:length:options:"), unsafe.Pointer(&values[0]), length, uint(0))
	if buffer == 0 {
		return 0, fmt.Errorf("Metal could not allocate %d bytes", length)
	}
	return buffer, nil
}

func errorText(nsErr objc.ID) string {
	if nsErr == 0 {
		return "unknown error"
	}
	return objc.Send[string](nsErr.Send(sel("localizedDescription")), sel("UTF8String"))
}
