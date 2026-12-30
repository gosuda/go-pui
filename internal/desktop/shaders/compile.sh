#!/bin/sh
# Compiles the shaders. Run it with go generate after changing one of them. It
# needs glslangValidator, which Debian has in glslang-tools.
set -e
cd "$(dirname "$0")"
for f in *.vert *.frag; do
	glslangValidator -V --target-env vulkan1.0 -o "$f.spv" "$f"
done
