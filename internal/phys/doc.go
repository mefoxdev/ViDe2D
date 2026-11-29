// Package phys is the pure (no I/O, no dependency on the rest of ViDe2D) part of
// collision bodies: the data of Body and Collider nodes, the pixel-mask codec
// and its baking into rectangles, the collision tag rules, and the geometry
// (overlap tests and axis sweeps). The format and the semantics are specified in
// docs/physics.md; the world side lives in internal/runtime (bodies.go).
//
// All arithmetic is plain float64 add, subtract, multiply, compare and sqrt,
// with every intermediate result wrapped in float64() so that no compiler may
// fuse operations into an FMA: the results are bit-identical on every machine.
package phys
