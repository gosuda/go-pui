// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/styled.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_macros/src/styles.rs

package gui

import "github.com/gosuda/go-pui/internal/layout"

// Block stacks the children vertically. This is the default.
func (d *DivElement) Block() *DivElement {
	d.layout.Display = layout.DisplayBlock
	return d
}

// Flex lays out the children with flexbox.
func (d *DivElement) Flex() *DivElement {
	d.layout.Display = layout.DisplayFlex
	return d
}

// Hidden removes the element from layout and does not draw it.
func (d *DivElement) Hidden() *DivElement {
	d.layout.Display = layout.DisplayNone
	return d
}

// Invisible keeps the space of the element but does not draw it or its children.
func (d *DivElement) Invisible() *DivElement {
	d.invisible = true
	return d
}

// FlexRow places flex items from left to right.
func (d *DivElement) FlexRow() *DivElement {
	d.layout.FlexDirection = layout.Row
	return d
}

// FlexRowReverse places flex items from right to left.
func (d *DivElement) FlexRowReverse() *DivElement {
	d.layout.FlexDirection = layout.RowReverse
	return d
}

// FlexCol places flex items from top to bottom.
func (d *DivElement) FlexCol() *DivElement {
	d.layout.FlexDirection = layout.Column
	return d
}

// FlexColReverse places flex items from bottom to top.
func (d *DivElement) FlexColReverse() *DivElement {
	d.layout.FlexDirection = layout.ColumnReverse
	return d
}

// FlexWrap lets flex items wrap onto new lines.
func (d *DivElement) FlexWrap() *DivElement {
	d.layout.FlexWrap = layout.Wrap
	return d
}

// FlexWrapReverse lets flex items wrap, with new lines placed before earlier ones.
func (d *DivElement) FlexWrapReverse() *DivElement {
	d.layout.FlexWrap = layout.WrapReverse
	return d
}

// FlexNowrap keeps flex items on one line. This is the default.
func (d *DivElement) FlexNowrap() *DivElement {
	d.layout.FlexWrap = layout.NoWrap
	return d
}

// Flex1 grows and shrinks the element, ignoring its own size.
func (d *DivElement) Flex1() *DivElement {
	d.layout.FlexGrow, d.layout.FlexShrink, d.basis = 1, 1, Relative(0)
	return d
}

// FlexAuto grows and shrinks the element, starting from its own size.
func (d *DivElement) FlexAuto() *DivElement {
	d.layout.FlexGrow, d.layout.FlexShrink, d.basis = 1, 1, Auto()
	return d
}

// FlexInitial lets the element shrink but not grow. This is the default.
func (d *DivElement) FlexInitial() *DivElement {
	d.layout.FlexGrow, d.layout.FlexShrink, d.basis = 0, 1, Auto()
	return d
}

// FlexNone keeps the element from growing or shrinking.
func (d *DivElement) FlexNone() *DivElement {
	d.layout.FlexGrow, d.layout.FlexShrink, d.basis = 0, 0, Auto()
	return d
}

// FlexGrow sets the share of free space the element takes.
func (d *DivElement) FlexGrow(factor float32) *DivElement {
	d.layout.FlexGrow = factor
	return d
}

// FlexShrink sets how much the element shrinks when space runs out.
func (d *DivElement) FlexShrink(factor float32) *DivElement {
	d.layout.FlexShrink = factor
	return d
}

// FlexBasis sets the main size before growing or shrinking.
func (d *DivElement) FlexBasis(v Length) *DivElement {
	d.basis = v
	return d
}

// ItemsStart aligns the children to the start of the cross axis.
func (d *DivElement) ItemsStart() *DivElement {
	d.layout.AlignItems = layout.Align{Keyword: layout.FlexStart}
	return d
}

// ItemsEnd aligns the children to the end of the cross axis.
func (d *DivElement) ItemsEnd() *DivElement {
	d.layout.AlignItems = layout.Align{Keyword: layout.FlexEnd}
	return d
}

// ItemsCenter centers the children on the cross axis.
func (d *DivElement) ItemsCenter() *DivElement {
	d.layout.AlignItems = layout.Align{Keyword: layout.Center}
	return d
}

// ItemsBaseline aligns the baselines of the children.
func (d *DivElement) ItemsBaseline() *DivElement {
	d.layout.AlignItems = layout.Align{Keyword: layout.Baseline}
	return d
}

// ItemsStretch stretches the children along the cross axis.
func (d *DivElement) ItemsStretch() *DivElement {
	d.layout.AlignItems = layout.Align{Keyword: layout.Stretch}
	return d
}

// SelfStart aligns the element to the start of its parent's cross axis.
func (d *DivElement) SelfStart() *DivElement {
	d.layout.AlignSelf = layout.Some(layout.Align{Keyword: layout.Start})
	return d
}

// SelfEnd aligns the element to the end of its parent's cross axis.
func (d *DivElement) SelfEnd() *DivElement {
	d.layout.AlignSelf = layout.Some(layout.Align{Keyword: layout.End})
	return d
}

// SelfFlexStart is like SelfStart, but follows the direction of the flex container.
func (d *DivElement) SelfFlexStart() *DivElement {
	d.layout.AlignSelf = layout.Some(layout.Align{Keyword: layout.FlexStart})
	return d
}

// SelfFlexEnd is like SelfEnd, but follows the direction of the flex container.
func (d *DivElement) SelfFlexEnd() *DivElement {
	d.layout.AlignSelf = layout.Some(layout.Align{Keyword: layout.FlexEnd})
	return d
}

// SelfCenter centers the element on its parent's cross axis.
func (d *DivElement) SelfCenter() *DivElement {
	d.layout.AlignSelf = layout.Some(layout.Align{Keyword: layout.Center})
	return d
}

// SelfBaseline aligns the baseline of the element with its siblings.
func (d *DivElement) SelfBaseline() *DivElement {
	d.layout.AlignSelf = layout.Some(layout.Align{Keyword: layout.Baseline})
	return d
}

// SelfStretch stretches the element along its parent's cross axis.
func (d *DivElement) SelfStretch() *DivElement {
	d.layout.AlignSelf = layout.Some(layout.Align{Keyword: layout.Stretch})
	return d
}

// JustifyStart packs the children at the start of the main axis.
func (d *DivElement) JustifyStart() *DivElement {
	d.layout.JustifyContent = layout.Align{Keyword: layout.Start}
	return d
}

// JustifyEnd packs the children at the end of the main axis.
func (d *DivElement) JustifyEnd() *DivElement {
	d.layout.JustifyContent = layout.Align{Keyword: layout.End}
	return d
}

// JustifyCenter centers the children on the main axis.
func (d *DivElement) JustifyCenter() *DivElement {
	d.layout.JustifyContent = layout.Align{Keyword: layout.Center}
	return d
}

// JustifyBetween puts equal space between children on the main axis.
func (d *DivElement) JustifyBetween() *DivElement {
	d.layout.JustifyContent = layout.Align{Keyword: layout.SpaceBetween}
	return d
}

// JustifyAround puts equal space around each child on the main axis.
func (d *DivElement) JustifyAround() *DivElement {
	d.layout.JustifyContent = layout.Align{Keyword: layout.SpaceAround}
	return d
}

// JustifyEvenly puts equal space between and outside children on the main axis.
func (d *DivElement) JustifyEvenly() *DivElement {
	d.layout.JustifyContent = layout.Align{Keyword: layout.SpaceEvenly}
	return d
}

// ContentStart packs the content at the start of the cross axis.
func (d *DivElement) ContentStart() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.FlexStart}
	return d
}

// ContentEnd packs the content at the end of the cross axis.
func (d *DivElement) ContentEnd() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.FlexEnd}
	return d
}

// ContentCenter centers the content on the cross axis.
func (d *DivElement) ContentCenter() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.Center}
	return d
}

// ContentBetween puts equal space between lines on the cross axis.
func (d *DivElement) ContentBetween() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.SpaceBetween}
	return d
}

// ContentAround puts equal space around each line on the cross axis.
func (d *DivElement) ContentAround() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.SpaceAround}
	return d
}

// ContentEvenly puts equal space between and outside lines on the cross axis.
func (d *DivElement) ContentEvenly() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.SpaceEvenly}
	return d
}

// ContentStretch stretches the lines to fill the cross axis.
func (d *DivElement) ContentStretch() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.Stretch}
	return d
}

// ContentNormal restores the default placement of lines.
func (d *DivElement) ContentNormal() *DivElement {
	d.layout.AlignContent = layout.Align{Keyword: layout.Normal}
	return d
}

// Gap sets the space between flex items and between lines.
func (d *DivElement) Gap(v DefiniteLength) *DivElement {
	d.gap = layout.Size[Length]{Width: v, Height: v}
	return d
}

// GapX sets the horizontal gap.
func (d *DivElement) GapX(v DefiniteLength) *DivElement {
	d.gap.Width = v
	return d
}

// GapY sets the vertical gap.
func (d *DivElement) GapY(v DefiniteLength) *DivElement {
	d.gap.Height = v
	return d
}

// Size sets the width and height.
func (d *DivElement) Size(v Length) *DivElement {
	d.size = layout.Size[Length]{Width: v, Height: v}
	return d
}

// W sets the width.
func (d *DivElement) W(v Length) *DivElement {
	d.size.Width = v
	return d
}

// H sets the height.
func (d *DivElement) H(v Length) *DivElement {
	d.size.Height = v
	return d
}

// MinSize sets the minimum width and height.
func (d *DivElement) MinSize(v Length) *DivElement {
	d.minSize = layout.Size[Length]{Width: v, Height: v}
	return d
}

// MinW sets the minimum width.
func (d *DivElement) MinW(v Length) *DivElement {
	d.minSize.Width = v
	return d
}

// MinH sets the minimum height.
func (d *DivElement) MinH(v Length) *DivElement {
	d.minSize.Height = v
	return d
}

// MaxSize sets the maximum width and height.
func (d *DivElement) MaxSize(v Length) *DivElement {
	d.maxSize = layout.Size[Length]{Width: v, Height: v}
	return d
}

// MaxW sets the maximum width.
func (d *DivElement) MaxW(v Length) *DivElement {
	d.maxSize.Width = v
	return d
}

// MaxH sets the maximum height.
func (d *DivElement) MaxH(v Length) *DivElement {
	d.maxSize.Height = v
	return d
}

// SizeFull fills the parent in both directions.
func (d *DivElement) SizeFull() *DivElement {
	return d.Size(Relative(1))
}

// WFull fills the width of the parent.
func (d *DivElement) WFull() *DivElement {
	return d.W(Relative(1))
}

// HFull fills the height of the parent.
func (d *DivElement) HFull() *DivElement {
	return d.H(Relative(1))
}

// AspectRatio sets the width divided by the height.
func (d *DivElement) AspectRatio(ratio float32) *DivElement {
	d.layout.AspectRatio = layout.Some(ratio)
	return d
}

// M sets the margin on all sides.
func (d *DivElement) M(v Length) *DivElement {
	d.margin = layout.Rect[Length]{Left: v, Right: v, Top: v, Bottom: v}
	return d
}

// Mx sets the left and right margin.
func (d *DivElement) Mx(v Length) *DivElement {
	d.margin.Left, d.margin.Right = v, v
	return d
}

// My sets the top and bottom margin.
func (d *DivElement) My(v Length) *DivElement {
	d.margin.Top, d.margin.Bottom = v, v
	return d
}

// Mt sets the top margin.
func (d *DivElement) Mt(v Length) *DivElement {
	d.margin.Top = v
	return d
}

// Mr sets the right margin.
func (d *DivElement) Mr(v Length) *DivElement {
	d.margin.Right = v
	return d
}

// Mb sets the bottom margin.
func (d *DivElement) Mb(v Length) *DivElement {
	d.margin.Bottom = v
	return d
}

// Ml sets the left margin.
func (d *DivElement) Ml(v Length) *DivElement {
	d.margin.Left = v
	return d
}

// P sets the padding on all sides.
func (d *DivElement) P(v DefiniteLength) *DivElement {
	d.padding = layout.Rect[Length]{Left: v, Right: v, Top: v, Bottom: v}
	return d
}

// Px sets the left and right padding.
func (d *DivElement) Px(v DefiniteLength) *DivElement {
	d.padding.Left, d.padding.Right = v, v
	return d
}

// Py sets the top and bottom padding.
func (d *DivElement) Py(v DefiniteLength) *DivElement {
	d.padding.Top, d.padding.Bottom = v, v
	return d
}

// Pt sets the top padding.
func (d *DivElement) Pt(v DefiniteLength) *DivElement {
	d.padding.Top = v
	return d
}

// Pr sets the right padding.
func (d *DivElement) Pr(v DefiniteLength) *DivElement {
	d.padding.Right = v
	return d
}

// Pb sets the bottom padding.
func (d *DivElement) Pb(v DefiniteLength) *DivElement {
	d.padding.Bottom = v
	return d
}

// Pl sets the left padding.
func (d *DivElement) Pl(v DefiniteLength) *DivElement {
	d.padding.Left = v
	return d
}

// Relative keeps the element in the flow and offsets it by its insets. This is the default.
func (d *DivElement) Relative() *DivElement {
	d.layout.Position = layout.Relative
	return d
}

// Absolute takes the element out of the flow and places it in its parent by its insets.
func (d *DivElement) Absolute() *DivElement {
	d.layout.Position = layout.Absolute
	return d
}

// Inset sets the distance from all four sides.
func (d *DivElement) Inset(v Length) *DivElement {
	d.inset = layout.Rect[Length]{Left: v, Right: v, Top: v, Bottom: v}
	return d
}

// Top sets the distance from the top.
func (d *DivElement) Top(v Length) *DivElement {
	d.inset.Top = v
	return d
}

// Right sets the distance from the right.
func (d *DivElement) Right(v Length) *DivElement {
	d.inset.Right = v
	return d
}

// Bottom sets the distance from the bottom.
func (d *DivElement) Bottom(v Length) *DivElement {
	d.inset.Bottom = v
	return d
}

// Left sets the distance from the left.
func (d *DivElement) Left(v Length) *DivElement {
	d.inset.Left = v
	return d
}

// OverflowHidden clips the children to the element, in a rectangle even if it has rounded corners.
func (d *DivElement) OverflowHidden() *DivElement {
	d.layout.Overflow = layout.Point[layout.Overflow]{X: layout.Hidden, Y: layout.Hidden}
	return d
}

// Bg sets the background color. It replaces a gradient.
func (d *DivElement) Bg(c Color) *DivElement {
	d.background, d.gradient = c, nil
	return d
}

// BgGradient fills the background with a gradient. It replaces the color of Bg.
func (d *DivElement) BgGradient(g LinearGradient) *DivElement {
	d.gradient = &g
	return d
}

// Border sets the border width on all sides. Borders also need a BorderColor.
func (d *DivElement) Border(w Pixels) *DivElement {
	d.border = AllEdges(w)
	return d
}

// BorderX sets the left and right border width.
func (d *DivElement) BorderX(w Pixels) *DivElement {
	d.border.Left, d.border.Right = w, w
	return d
}

// BorderY sets the top and bottom border width.
func (d *DivElement) BorderY(w Pixels) *DivElement {
	d.border.Top, d.border.Bottom = w, w
	return d
}

// BorderT sets the top border width.
func (d *DivElement) BorderT(w Pixels) *DivElement {
	d.border.Top = w
	return d
}

// BorderR sets the right border width.
func (d *DivElement) BorderR(w Pixels) *DivElement {
	d.border.Right = w
	return d
}

// BorderB sets the bottom border width.
func (d *DivElement) BorderB(w Pixels) *DivElement {
	d.border.Bottom = w
	return d
}

// BorderL sets the left border width.
func (d *DivElement) BorderL(w Pixels) *DivElement {
	d.border.Left = w
	return d
}

// BorderColor sets the border color.
func (d *DivElement) BorderColor(c Color) *DivElement {
	d.borderColor = c
	return d
}

// BorderDashed draws the border as dashes, which are twice as long as the
// border is wide. The gaps are adjusted so that the dashes fit.
func (d *DivElement) BorderDashed() *DivElement {
	d.dashed = true
	return d
}

// Rounded sets the radius of all corners.
func (d *DivElement) Rounded(r Pixels) *DivElement {
	d.radii = AllCorners(r)
	return d
}

// RoundedT sets the radius of the top corners.
func (d *DivElement) RoundedT(r Pixels) *DivElement {
	d.radii.TopLeft, d.radii.TopRight = r, r
	return d
}

// RoundedR sets the radius of the right corners.
func (d *DivElement) RoundedR(r Pixels) *DivElement {
	d.radii.TopRight, d.radii.BottomRight = r, r
	return d
}

// RoundedB sets the radius of the bottom corners.
func (d *DivElement) RoundedB(r Pixels) *DivElement {
	d.radii.BottomRight, d.radii.BottomLeft = r, r
	return d
}

// RoundedL sets the radius of the left corners.
func (d *DivElement) RoundedL(r Pixels) *DivElement {
	d.radii.TopLeft, d.radii.BottomLeft = r, r
	return d
}

// RoundedTL sets the radius of the top left corner.
func (d *DivElement) RoundedTL(r Pixels) *DivElement {
	d.radii.TopLeft = r
	return d
}

// RoundedTR sets the radius of the top right corner.
func (d *DivElement) RoundedTR(r Pixels) *DivElement {
	d.radii.TopRight = r
	return d
}

// RoundedBR sets the radius of the bottom right corner.
func (d *DivElement) RoundedBR(r Pixels) *DivElement {
	d.radii.BottomRight = r
	return d
}

// RoundedBL sets the radius of the bottom left corner.
func (d *DivElement) RoundedBL(r Pixels) *DivElement {
	d.radii.BottomLeft = r
	return d
}

// Shadow sets the shadows, from bottom to top.
func (d *DivElement) Shadow(shadows ...BoxShadow) *DivElement {
	d.shadows = shadows
	return d
}

// Opacity fades the element and its children, from 0 for transparent to 1 for opaque.
func (d *DivElement) Opacity(v float32) *DivElement {
	d.opacity = v
	return d
}
