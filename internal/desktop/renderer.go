// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/metal_renderer.rs

//go:build linux || windows

package desktop

import (
	"embed"
	"fmt"
	"unsafe"
	"weak"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/scene"
)

//go:generate sh shaders/compile.sh

//go:embed shaders/*.spv shaders/*.dxil
var shaders embed.FS

// shaderFormats are for Vulkan and Direct3D 12.
const shaderFormats = sdl.GPU_SHADERFORMAT_SPIRV | sdl.GPU_SHADERFORMAT_DXIL

type renderer struct {
	device       *sdl.GPUDevice
	pipelines    [9]*sdl.GPUGraphicsPipeline // by scene.Kind
	sampler      *sdl.GPUSampler             // for glyphs, whose shaders read single texels
	smooth       *sdl.GPUSampler             // for images
	atlas        *atlas
	quads        instances
	shadows      instances
	glyphs       instances
	images       instances
	waves        instances
	gradients    instances
	insetShadows instances
	textures     textures
}

func newRenderer(device *sdl.GPUDevice, format sdl.GPUTextureFormat) (*renderer, error) {
	r := &renderer{device: device, atlas: newAtlas(device), textures: textures{}}
	for kind, p := range [...]struct {
		vertex, fragment string
		samplers         uint32
	}{
		scene.Quads:        {"quad", "quad", 0},
		scene.Shadows:      {"shadow", "shadow", 0},
		scene.Glyphs:       {"glyph", "glyph", 1},
		scene.ColorGlyphs:  {"glyph", "color_glyph", 1},
		scene.Images:       {"image", "image", 1},
		scene.Waves:        {"wave", "wave", 0},
		scene.DashedQuads:  {"quad", "dashed_quad", 0},
		scene.Gradients:    {"gradient", "gradient", 0},
		scene.InsetShadows: {"inset_shadow", "inset_shadow", 0},
	} {
		pipeline, err := r.newPipeline(p.vertex, p.fragment, p.samplers, format)
		if err != nil {
			r.release()
			return nil, fmt.Errorf("create %s pipeline: %w", p.fragment, err)
		}
		r.pipelines[kind] = pipeline
	}
	var err error
	if r.sampler, err = device.CreateSampler(&sdl.GPUSamplerCreateInfo{}); err != nil {
		r.release()
		return nil, fmt.Errorf("create a sampler: %w", err)
	}
	if r.smooth, err = device.CreateSampler(&sdl.GPUSamplerCreateInfo{
		MinFilter: sdl.GPU_FILTER_LINEAR, MagFilter: sdl.GPU_FILTER_LINEAR, MipmapMode: sdl.GPU_SAMPLERMIPMAPMODE_LINEAR,
		AddressModeU: sdl.GPU_SAMPLERADDRESSMODE_CLAMP_TO_EDGE, AddressModeV: sdl.GPU_SAMPLERADDRESSMODE_CLAMP_TO_EDGE,
		MaxLod: 32, // more than any texture has
	}); err != nil {
		r.release()
		return nil, fmt.Errorf("create a sampler: %w", err)
	}
	return r, nil
}

func (r *renderer) newPipeline(vertexName, fragmentName string, samplers uint32, format sdl.GPUTextureFormat) (*sdl.GPUGraphicsPipeline, error) {
	vertex, err := r.newShader(vertexName+".vert", sdl.GPU_SHADERSTAGE_VERTEX, 1, 0)
	if err != nil {
		return nil, err
	}
	defer r.device.ReleaseShader(vertex)
	fragment, err := r.newShader(fragmentName+".frag", sdl.GPU_SHADERSTAGE_FRAGMENT, 0, samplers)
	if err != nil {
		return nil, err
	}
	defer r.device.ReleaseShader(fragment)
	return r.device.CreateGraphicsPipeline(&sdl.GPUGraphicsPipelineCreateInfo{
		VertexShader:   vertex,
		FragmentShader: fragment,
		PrimitiveType:  sdl.GPU_PRIMITIVETYPE_TRIANGLESTRIP,
		TargetInfo: sdl.GPUGraphicsPipelineTargetInfo{
			ColorTargetDescriptions: []sdl.GPUColorTargetDescription{{
				Format: format,
				BlendState: sdl.GPUColorTargetBlendState{
					EnableBlend:         true,
					SrcColorBlendfactor: sdl.GPU_BLENDFACTOR_SRC_ALPHA,
					DstColorBlendfactor: sdl.GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA,
					ColorBlendOp:        sdl.GPU_BLENDOP_ADD,
					SrcAlphaBlendfactor: sdl.GPU_BLENDFACTOR_ONE,
					DstAlphaBlendfactor: sdl.GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA,
					AlphaBlendOp:        sdl.GPU_BLENDOP_ADD,
				},
			}},
		},
	})
}

func (r *renderer) newShader(name string, stage sdl.GPUShaderStage, uniforms, samplers uint32) (*sdl.GPUShader, error) {
	extension, format := ".spv", sdl.GPU_SHADERFORMAT_SPIRV
	if r.device.ShaderFormats()&sdl.GPU_SHADERFORMAT_DXIL != 0 {
		extension, format = ".dxil", sdl.GPU_SHADERFORMAT_DXIL
	}
	code, err := shaders.ReadFile("shaders/" + name + extension)
	if err != nil {
		return nil, err
	}
	return r.device.CreateGPUShader(&sdl.GPUShaderCreateInfo{
		Code:              code,
		Entrypoint:        "main",
		Format:            format,
		Stage:             stage,
		NumSamplers:       samplers,
		NumStorageBuffers: 1,
		NumUniformBuffers: uniforms,
	})
}

// release frees everything except the device.
func (r *renderer) release() {
	for _, p := range r.pipelines {
		if p != nil {
			r.device.ReleaseGraphicsPipeline(p)
		}
	}
	if r.sampler != nil {
		r.device.ReleaseSampler(r.sampler)
	}
	if r.smooth != nil {
		r.device.ReleaseSampler(r.smooth)
	}
	r.textures.release(r.device)
	r.atlas.release()
	r.quads.release(r.device)
	r.shadows.release(r.device)
	r.glyphs.release(r.device)
	r.images.release(r.device)
	r.waves.release(r.device)
	r.gradients.release(r.device)
	r.insetShadows.release(r.device)
}

// encode records s into commands. The texture has the given size in pixels. It
// starts out black, or transparent and then gets premultiplied colors.
func (r *renderer) encode(commands *sdl.GPUCommandBuffer, texture *sdl.GPUTexture, width, height uint32, transparent bool, s *scene.Scene) error {
	// Uploads are not allowed inside a render pass.
	if err := upload(r.device, commands, &r.quads, s.Quads); err != nil {
		return err
	}
	if err := upload(r.device, commands, &r.shadows, s.Shadows); err != nil {
		return err
	}
	if err := upload(r.device, commands, &r.glyphs, s.Glyphs); err != nil {
		return err
	}
	if err := upload(r.device, commands, &r.images, s.Images); err != nil {
		return err
	}
	if err := upload(r.device, commands, &r.waves, s.Waves); err != nil {
		return err
	}
	if err := upload(r.device, commands, &r.gradients, s.Gradients); err != nil {
		return err
	}
	if err := upload(r.device, commands, &r.insetShadows, s.InsetShadows); err != nil {
		return err
	}
	r.textures.add(r.device, commands, s.Textures)
	if err := r.atlas.upload(commands); err != nil {
		return err
	}
	viewport := [1]viewport{{width: float32(width), height: float32(height)}}
	background := sdl.FColor{A: 1}
	if transparent {
		background.A = 0
	}
	pass := commands.BeginRenderPass([]sdl.GPUColorTargetInfo{{
		Texture:    texture,
		ClearColor: background,
		LoadOp:     sdl.GPU_LOADOP_CLEAR,
		StoreOp:    sdl.GPU_STOREOP_STORE,
	}}, nil)
	defer pass.End()
	for _, batch := range s.Batches {
		var buffer *sdl.GPUBuffer
		switch batch.Kind {
		case scene.Quads, scene.DashedQuads:
			buffer = r.quads.buffer
		case scene.Shadows:
			buffer = r.shadows.buffer
		case scene.Waves:
			buffer = r.waves.buffer
		case scene.Gradients:
			buffer = r.gradients.buffer
		case scene.InsetShadows:
			buffer = r.insetShadows.buffer
		case scene.Glyphs, scene.ColorGlyphs:
			buffer = r.glyphs.buffer
			page := r.atlas.pages[batch.Kind == scene.ColorGlyphs][batch.Page]
			pass.BindFragmentSamplers([]sdl.GPUTextureSamplerBinding{{Texture: page.texture, Sampler: r.sampler}})
		case scene.Images:
			buffer = r.images.buffer
			picture := r.textures[weak.Make(s.Textures[batch.Page])]
			if picture == nil {
				continue
			}
			pass.BindFragmentSamplers([]sdl.GPUTextureSamplerBinding{{Texture: picture, Sampler: r.smooth}})
		default:
			return fmt.Errorf("primitives of kind %d are not supported", batch.Kind)
		}
		pass.BindGraphicsPipeline(r.pipelines[batch.Kind])
		pass.BindVertexStorageBuffers([]*sdl.GPUBuffer{buffer})
		pass.BindFragmentStorageBuffers([]*sdl.GPUBuffer{buffer})
		// Direct3D does not add the first instance to the shader's instance number.
		viewport[0].firstInstance = int32(batch.Start)
		commands.PushVertexUniformData(0, bytesOf(viewport[:]))
		pass.DrawPrimitives(4, uint32(batch.Count), 0, 0)
	}
	return nil
}

// viewport is the uniform block of the vertex shaders.
type viewport struct {
	width, height float32
	firstInstance int32
	_             int32
}

// instances is a buffer for the primitives of one kind. It is kept for the next
// frames, and grows when they need more room.
type instances struct {
	buffer   *sdl.GPUBuffer
	transfer *sdl.GPUTransferBuffer
	size     uint32
}

func (i *instances) release(device *sdl.GPUDevice) {
	if i.buffer != nil {
		device.ReleaseBuffer(i.buffer)
	}
	if i.transfer != nil {
		device.ReleaseTransferBuffer(i.transfer)
	}
	*i = instances{}
}

func (i *instances) grow(device *sdl.GPUDevice, size uint32) (err error) {
	if size <= i.size {
		return nil
	}
	size = max(size, 2*i.size)
	i.release(device) // SDL waits until the GPU is done with them
	i.buffer, err = device.CreateBuffer(&sdl.GPUBufferCreateInfo{Usage: sdl.GPU_BUFFERUSAGE_GRAPHICS_STORAGE_READ, Size: size})
	if err != nil {
		return fmt.Errorf("allocate %d bytes: %w", size, err)
	}
	i.transfer, err = device.CreateTransferBuffer(&sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD, Size: size})
	if err != nil {
		return fmt.Errorf("allocate %d bytes: %w", size, err)
	}
	i.size = size
	return nil
}

// upload copies values to the GPU.
func upload[T any](device *sdl.GPUDevice, commands *sdl.GPUCommandBuffer, i *instances, values []T) error {
	if len(values) == 0 {
		return nil
	}
	data := bytesOf(values)
	if err := i.grow(device, uint32(len(data))); err != nil {
		return err
	}
	// Cycling leaves the data alone that earlier frames still use.
	address, err := device.MapTransferBuffer(i.transfer, true)
	if err != nil {
		return err
	}
	copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&address)), len(data)), data)
	device.UnmapTransferBuffer(i.transfer)
	pass := commands.BeginCopyPass()
	pass.UploadToGPUBuffer(&sdl.GPUTransferBufferLocation{TransferBuffer: i.transfer},
		&sdl.GPUBufferRegion{Buffer: i.buffer, Size: uint32(len(data))}, true)
	pass.End()
	return nil
}

func bytesOf[T any](values []T) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(values))), len(values)*int(unsafe.Sizeof(*new(T))))
}
