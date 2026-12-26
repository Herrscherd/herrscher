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
	centeredSides         = 2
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
	shown := squareAroundCircle(frame, side)
	size := shown.Dx()
	origin := bounds.Min.Add(image.Pt(bounds.Dx()-side, bounds.Dy()-side).Div(centeredSides)).Add(shown.Min)
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	for row := range size {
		for column := range size {
			from := origin.Add(turnedPoint(frame.Turn, size, image.Pt(column, row)))
			out.Set(column, row, source.At(from.X, from.Y))
		}
	}
	return out
}

func squareAroundCircle(frame AvatarFrame, side int) image.Rectangle {
	radius := side * circleRadiusPercent / frame.Zoom
	start := float64(side)/centeredSides - float64(radius)
	left := int(math.Floor(start + frame.X*float64(side)/circleDiameterPercent))
	top := int(math.Floor(start + frame.Y*float64(side)/circleDiameterPercent))
	size := max(radius+radius, 1)
	return image.Rect(left, top, left+size, top+size)
}

func turnedPoint(turn, size int, shown image.Point) image.Point {
	last := size - 1
	switch turn {
	case turnRight:
		return image.Pt(shown.Y, last-shown.X)
	case turnHalf:
		return image.Pt(last-shown.X, last-shown.Y)
	case turnLeft:
		return image.Pt(last-shown.Y, shown.X)
	}
	return shown
}
