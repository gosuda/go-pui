#!/bin/sh
# Compiles the shaders for Vulkan (.spv) and Direct3D 12 (.dxil). Run it with go
# generate after changing one of them. It needs glslangValidator and spirv-cross,
# which Debian has in glslang-tools and spirv-cross, and dxc from
# https://github.com/microsoft/DirectXShaderCompiler/releases.
set -e
cd "$(dirname "$0")"
hlsl=$(mktemp)
trap 'rm -f "$hlsl"' EXIT
for f in *.vert *.frag; do
	glslangValidator -V --target-env vulkan1.0 -o "$f.spv" "$f"
	spirv-cross "$f.spv" --hlsl --shader-model 60 --output "$hlsl"
	case $f in
	*.vert) profile=vs_6_0 ;;
	*.frag) profile=ps_6_0 ;;
	esac
	dxc -T "$profile" -E main -Fo "$f.dxil" "$hlsl"
done
