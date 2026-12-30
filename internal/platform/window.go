// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package platform

import "github.com/gosuda/go-pui/internal/scene"

// DrawFunc adds a frame's primitives to s. The size is in points, and scale is
// the number of device pixels per point.
type DrawFunc func(s *scene.Scene, width, height, scale float64)
