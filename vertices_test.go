// Copyright 2026 The Ebitengine Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ebiten

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/internal/graphics"
)

// oldAdjustPositionF32 is adjustPositionF32 as it was before fillTriangleVertices.
func oldAdjustPositionF32(i *Image, x, y float32) (float32, float32) {
	if i.isSubImage() {
		or := i.original.Bounds()
		x -= float32(or.Min.X)
		y -= float32(or.Min.Y)
		return x, y
	}

	r := i.Bounds()
	x -= float32(r.Min.X)
	y -= float32(r.Min.Y)
	return x, y
}

// oldFillTriangleVertices is the loop of DrawTriangles32 as it was before fillTriangleVertices.
func oldFillTriangleVertices(vs []float32, vertices []Vertex, dst, img *Image, cr, cg, cb, ca float32, mode ColorScaleMode) {
	if mode == ColorScaleModeStraightAlpha {
		for i := range vertices {
			vs := vs[i*graphics.VertexFloatCount : i*graphics.VertexFloatCount+8]
			dx, dy := oldAdjustPositionF32(dst, vertices[i].DstX, vertices[i].DstY)
			vs[0] = dx
			vs[1] = dy
			sx, sy := oldAdjustPositionF32(img, vertices[i].SrcX, vertices[i].SrcY)
			vs[2] = sx
			vs[3] = sy
			vs[4] = vertices[i].ColorR * vertices[i].ColorA * cr
			vs[5] = vertices[i].ColorG * vertices[i].ColorA * cg
			vs[6] = vertices[i].ColorB * vertices[i].ColorA * cb
			vs[7] = vertices[i].ColorA * ca
		}
	} else {
		for i := range vertices {
			vs := vs[i*graphics.VertexFloatCount : i*graphics.VertexFloatCount+8]
			dx, dy := oldAdjustPositionF32(dst, vertices[i].DstX, vertices[i].DstY)
			vs[0] = dx
			vs[1] = dy
			sx, sy := oldAdjustPositionF32(img, vertices[i].SrcX, vertices[i].SrcY)
			vs[2] = sx
			vs[3] = sy
			vs[4] = vertices[i].ColorR * cr
			vs[5] = vertices[i].ColorG * cg
			vs[6] = vertices[i].ColorB * cb
			vs[7] = vertices[i].ColorA * ca
		}
	}
}

// oldFillShaderVertices is the loop of DrawTrianglesShader32 as it was before fillShaderVertices.
func oldFillShaderVertices(vs []float32, vertices []Vertex, dst, src *Image) {
	for i := range vertices {
		vs := vs[i*graphics.VertexFloatCount : i*graphics.VertexFloatCount+12]
		dx, dy := oldAdjustPositionF32(dst, vertices[i].DstX, vertices[i].DstY)
		vs[0] = dx
		vs[1] = dy
		sx, sy := vertices[i].SrcX, vertices[i].SrcY
		if src != nil {
			sx, sy = oldAdjustPositionF32(src, sx, sy)
		}
		vs[2] = sx
		vs[3] = sy
		vs[4] = vertices[i].ColorR
		vs[5] = vertices[i].ColorG
		vs[6] = vertices[i].ColorB
		vs[7] = vertices[i].ColorA
		vs[8] = vertices[i].Custom0
		vs[9] = vertices[i].Custom1
		vs[10] = vertices[i].Custom2
		vs[11] = vertices[i].Custom3
	}
}

// specialFloats are values whose bits an extra operation could change.
// NaN is left out on purpose. A CPU may change the bits of a NaN in any arithmetic,
// so the old code did not keep them either.
var specialFloats = []float32{
	0, float32(math.Copysign(0, -1)), 1, -1, 0.5, 1e-40, -1e-40, math.SmallestNonzeroFloat32,
	math.MaxFloat32, -math.MaxFloat32, float32(math.Inf(1)), float32(math.Inf(-1)), 16777217, 1e7,
}

func randomFloat(r *rand.Rand) float32 {
	switch r.IntN(4) {
	case 0:
		return specialFloats[r.IntN(len(specialFloats))]
	case 1:
		return r.Float32()
	case 2:
		return float32(r.IntN(4096) - 2048)
	default:
		return (r.Float32() - 0.5) * 1e5
	}
}

func randomVertices(r *rand.Rand, n int) []Vertex {
	vs := make([]Vertex, n)
	for i := range vs {
		vs[i] = Vertex{
			DstX: randomFloat(r), DstY: randomFloat(r),
			SrcX: randomFloat(r), SrcY: randomFloat(r),
			ColorR: randomFloat(r), ColorG: randomFloat(r), ColorB: randomFloat(r), ColorA: randomFloat(r),
			Custom0: randomFloat(r), Custom1: randomFloat(r), Custom2: randomFloat(r), Custom3: randomFloat(r),
		}
	}
	return vs
}

// testImages returns images at the origin, sub-images, images with a custom origin and their sub-images.
// The names say which.
func testImages(t testing.TB) ([]*Image, []string) {
	plain := NewImage(64, 48)
	custom := NewImageWithOptions(image.Rect(-37, 21, 40, 90), nil)
	unmanaged := NewImageWithOptions(image.Rect(0, 0, 32, 32), &NewImageOptions{Unmanaged: true})
	imgs := []*Image{
		plain,
		unmanaged,
		plain.SubImage(image.Rect(0, 0, 16, 16)).(*Image),
		plain.SubImage(image.Rect(5, 7, 30, 40)).(*Image),
		plain.SubImage(image.Rect(3, 0, 30, 40)).(*Image),
		custom,
		custom.SubImage(image.Rect(-10, 30, 20, 60)).(*Image),
		custom.SubImage(image.Rect(0, 0, 20, 60)).(*Image),
	}
	names := []string{"plain", "unmanaged", "sub at origin", "sub", "sub with y 0", "custom origin", "sub of custom", "sub of custom at 0"}
	t.Cleanup(func() {
		plain.Deallocate()
		custom.Deallocate()
		unmanaged.Deallocate()
	})
	return imgs, names
}

// colorScales are color scales to try, besides random ones.
var colorScales = [][4]float32{
	{1, 1, 1, 1},
	{1, 1, 1, 0.5},
	{0.5, 1, 1, 1},
	{0, 0, 0, 0},
	{float32(math.Copysign(0, -1)), 1, 1, 1},
	{2, 3, 4, 1},
}

// sameBits checks that got and want have the same bits. If vertices is not nil, a custom value
// of a vertex in got may also be the vertex's own custom value, because DrawTriangles32 never set
// the custom values and the built-in shaders do not read them.
func sameBits(t *testing.T, name string, got, want []float32, vertices []Vertex) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: len %d, want %d", name, len(got), len(want))
	}
	for i := range got {
		if j := i % graphics.VertexFloatCount; vertices != nil && j >= 8 {
			v := &vertices[i/graphics.VertexFloatCount]
			if math.Float32bits(got[i]) == math.Float32bits([4]float32{v.Custom0, v.Custom1, v.Custom2, v.Custom3}[j-8]) {
				continue
			}
		}
		if math.Float32bits(got[i]) != math.Float32bits(want[i]) {
			t.Fatalf("%s: value %d (vertex %d, field %d) is %v (%#08x), want %v (%#08x)",
				name, i, i/graphics.VertexFloatCount, i%graphics.VertexFloatCount,
				got[i], math.Float32bits(got[i]), want[i], math.Float32bits(want[i]))
		}
	}
}

// TestFillTriangleVerticesSameBits checks that fillTriangleVertices fills the internal vertex buffer
// with the same bits as the old loop of DrawTriangles32, and that fillShaderVertices does the same
// as the old loop of DrawTrianglesShader32. The cases cover random vertices with values such as -0,
// infinities and subnormal numbers, color scales of 1 and random ones, both color scale modes,
// images at the origin, sub-images, images with a custom origin and no vertices at all.
func TestFillTriangleVerticesSameBits(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	imgs, names := testImages(t)
	modes := []ColorScaleMode{ColorScaleModeStraightAlpha, ColorScaleModePremultipliedAlpha}

	var cases int
	for _, n := range []int{0, 1, 3, 100} {
		for di, dst := range imgs {
			for si, src := range imgs {
				scales := append([][4]float32{}, colorScales...)
				for range 3 {
					scales = append(scales, [4]float32{randomFloat(r), randomFloat(r), randomFloat(r), randomFloat(r)})
				}
				for _, mode := range modes {
					for _, s := range scales {
						vertices := randomVertices(r, n)
						// Both buffers start with the same values, so a value that either function leaves alone
						// must be the same too.
						want := make([]float32, n*graphics.VertexFloatCount)
						for i := range want {
							want[i] = randomFloat(r)
						}
						got := append([]float32{}, want...)
						oldFillTriangleVertices(want, vertices, dst, src, s[0], s[1], s[2], s[3], mode)
						fillTriangleVertices(got, vertices, dst, src, s[0], s[1], s[2], s[3], mode)
						sameBits(t, fmt.Sprintf("DrawTriangles32, %d vertices, dst %s, src %s, mode %d, scale %v", n, names[di], names[si], mode, s), got, want, vertices)
						cases++
					}
				}

				vertices := randomVertices(r, n)
				want := make([]float32, n*graphics.VertexFloatCount)
				got := make([]float32, n*graphics.VertexFloatCount)
				oldFillShaderVertices(want, vertices, dst, src)
				fillShaderVertices(got, vertices, dst, src)
				sameBits(t, fmt.Sprintf("DrawTrianglesShader32, %d vertices, dst %s, src %s", n, names[di], names[si]), got, want, nil)
				if si == 0 {
					oldFillShaderVertices(want, vertices, dst, nil)
					fillShaderVertices(got, vertices, dst, nil)
					sameBits(t, fmt.Sprintf("DrawTrianglesShader32, %d vertices, dst %s, no src", n, names[di]), got, want, nil)
				}
			}
		}
	}
	if cases == 0 {
		t.Fatal("no cases ran")
	}
}

// gameVertices returns vertices like those of a game, on a 1920x1080 screen and a 2048x2048 atlas,
// with colors between 0 and 1.
func gameVertices(r *rand.Rand, n int) []Vertex {
	vs := make([]Vertex, n)
	for i := range vs {
		vs[i] = Vertex{
			DstX: r.Float32() * 1920, DstY: r.Float32() * 1080,
			SrcX: r.Float32() * 2048, SrcY: r.Float32() * 2048,
			ColorR: r.Float32(), ColorG: r.Float32(), ColorB: r.Float32(), ColorA: r.Float32(),
		}
	}
	return vs
}

func BenchmarkFillTriangleVertices(b *testing.B) {
	imgs, _ := testImages(b)
	plain, sub := imgs[0], imgs[3]
	r := rand.New(rand.NewPCG(3, 4))
	type kind struct {
		name           string
		dst, src       *Image
		cr, cg, cb, ca float32
		mode           ColorScaleMode
	}
	kinds := []kind{
		{"premultiplied", plain, plain, 1, 1, 1, 1, ColorScaleModePremultipliedAlpha},
		{"straight", plain, plain, 1, 1, 1, 1, ColorScaleModeStraightAlpha},
		{"premultiplied-scaled-sub", sub, sub, 0.5, 1, 1, 0.75, ColorScaleModePremultipliedAlpha},
	}
	fills := []struct {
		name string
		f    func(vs []float32, vertices []Vertex, dst, src *Image, cr, cg, cb, ca float32, mode ColorScaleMode)
	}{
		{"old", oldFillTriangleVertices},
		{"new", fillTriangleVertices},
	}
	for _, n := range []int{1000, 50000} {
		vertices := gameVertices(r, n)
		vs := make([]float32, n*graphics.VertexFloatCount)
		for _, k := range kinds {
			for _, f := range fills {
				b.Run(fmt.Sprintf("%s/%s/%d", k.name, f.name, n), func(b *testing.B) {
					for b.Loop() {
						f.f(vs, vertices, k.dst, k.src, k.cr, k.cg, k.cb, k.ca, k.mode)
					}
				})
			}
		}
	}
}
