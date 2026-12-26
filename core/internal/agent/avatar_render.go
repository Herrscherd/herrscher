package agent

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
)

const (
	circleDiameterPercent = 100
	circleRadiusPercent   = 50
	turnRight             = 90
	turnHalf              = 180
	turnLeft              = 270
)

// RenderAvatarFrame crops a picture to the square around the circle the framing shows, turns it clockwise by the framing's turn, and returns it as a PNG.
func RenderAvatarFrame(content []byte, frame AvatarFrame) ([]byte, error) {
	if err := frame.Validate(); err != nil {
		return nil, err
	}
	source, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, &AvatarRefusedError{Reason: AvatarRefusedFormat}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, renderFrame(source, frame)); err != nil {
		return nil, fmt.Errorf("encode framed picture: %w", err)
	}
	return out.Bytes(), nil
}

func renderFrame(source image.Image, frame AvatarFrame) *image.RGBA {
	bounds := source.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	left, top, size := circleIn(frame, side)
	originX := bounds.Min.X + (bounds.Dx()-side)/2 + left
	originY := bounds.Min.Y + (bounds.Dy()-side)/2 + top
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	for dy := range size {
		for dx := range size {
			sx, sy := turnedPoint(frame.Turn, size, dx, dy)
			out.Set(dx, dy, source.At(originX+sx, originY+sy))
		}
	}
	return out
}

func circleIn(frame AvatarFrame, side int) (int, int, int) {
	radius := side * circleRadiusPercent / frame.Zoom
	start := float64(side)/2 - float64(radius)
	left := int(math.Floor(start + frame.X*float64(side)/circleDiameterPercent))
	top := int(math.Floor(start + frame.Y*float64(side)/circleDiameterPercent))
	return left, top, radius * 2
}

func turnedPoint(turn, size, dx, dy int) (int, int) {
	last := size - 1
	switch turn {
	case turnRight:
		return dy, last - dx
	case turnHalf:
		return last - dx, last - dy
	case turnLeft:
		return last - dy, dx
	}
	return dx, dy
}
