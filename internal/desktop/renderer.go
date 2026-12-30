// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/metal_renderer.rs

//go:build linux

package desktop

import (
	"embed"
	"fmt"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/scene"
)

//go:generate sh shaders/compile.sh

//go:embed shaders/*.spv
var shaders embed.FS

type renderer struct {
	device    *sdl.GPUDevice
	pipelines [2]*sdl.GPUGraphicsPipeline // by scene.Kind
	quads     instances
	shadows   instances
}

func newRenderer(device *sdl.GPUDevice, format sdl.GPUTextureFormat) (*renderer, error) {
	r := &renderer{device: device}
	for kind, name := range [...]string{scene.Quads: "quad", scene.Shadows: "shadow"} {
		p, err := r.newPipeline(name, format)
		if err != nil {
			r.release()
			return nil, fmt.Errorf("create %s pipeline: %w", name, err)
		}
		r.pipelines[kind] = p
	}
	return r, nil
}

func (r *renderer) newPipeline(name string, format sdl.GPUTextureFormat) (*sdl.GPUGraphicsPipeline, error) {
	vertex, err := r.newShader(name+".vert", sdl.GPU_SHADERSTAGE_VERTEX, 1)
	if err != nil {
		return nil, err
	}
	defer r.device.ReleaseShader(vertex)
	fragment, err := r.newShader(name+".frag", sdl.GPU_SHADERSTAGE_FRAGMENT, 0)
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

func (r *renderer) newShader(name string, stage sdl.GPUShaderStage, uniforms uint32) (*sdl.GPUShader, error) {
	code, err := shaders.ReadFile("shaders/" + name + ".spv")
	if err != nil {
		return nil, err
	}
	return r.device.CreateGPUShader(&sdl.GPUShaderCreateInfo{
		Code:              code,
		Entrypoint:        "main",
		Format:            sdl.GPU_SHADERFORMAT_SPIRV,
		Stage:             stage,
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
	r.quads.release(r.device)
	r.shadows.release(r.device)
}

// encode records s into commands. The texture has the given size in pixels.
func (r *renderer) encode(commands *sdl.GPUCommandBuffer, texture *sdl.GPUTexture, width, height uint32, s *scene.Scene) error {
	// Uploads are not allowed inside a render pass.
	if err := upload(r.device, commands, &r.quads, s.Quads); err != nil {
		return err
	}
	if err := upload(r.device, commands, &r.shadows, s.Shadows); err != nil {
		return err
	}
	viewport := [2]float32{float32(width), float32(height)}
	commands.PushVertexUniformData(0, bytesOf(viewport[:]))
	pass := commands.BeginRenderPass([]sdl.GPUColorTargetInfo{{
		Texture:    texture,
		ClearColor: sdl.FColor{A: 1},
		LoadOp:     sdl.GPU_LOADOP_CLEAR,
		StoreOp:    sdl.GPU_STOREOP_STORE,
	}}, nil)
	defer pass.End()
	for _, batch := range s.Batches {
		var buffer *sdl.GPUBuffer
		switch batch.Kind {
		case scene.Quads:
			buffer = r.quads.buffer
		case scene.Shadows:
			buffer = r.shadows.buffer
		default:
			return fmt.Errorf("primitives of kind %d are not supported", batch.Kind)
		}
		pass.BindGraphicsPipeline(r.pipelines[batch.Kind])
		pass.BindVertexStorageBuffers([]*sdl.GPUBuffer{buffer})
		pass.BindFragmentStorageBuffers([]*sdl.GPUBuffer{buffer})
		pass.DrawPrimitives(4, uint32(batch.Count), 0, uint32(batch.Start))
	}
	return nil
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
