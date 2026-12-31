package density

import (
	"encoding/json"
	"fmt"
)

// splinePoint is one place of a spline: where it is, which way it runs, and the
// spline the value of that place is.
type splinePoint struct {
	location   float32
	derivative float32
	value      *spline
}

// spline reads the value of a place of a coordinate. It is either a number, which
// every place takes, or points of a coordinate.
type spline struct {
	coordinate node
	points     []splinePoint
	fixed      *float32 // a spline of one number
}

func (s *spline) at(x, y, z int32) float32 {
	if s.fixed != nil {
		return *s.fixed
	}
	v := s.coordinate.at(x, y, z)

	// The last point at or before the place.
	i := 0
	for k := range s.points {
		if s.points[k].location <= v {
			i = k
		}
	}

	// Before the first point and after the last one the spline is a straight line.
	if v < s.points[0].location || i == len(s.points)-1 {
		p := s.points[i]
		w := p.value.at(x, y, z)
		if p.derivative == 0 {
			return w
		}
		return w + float32(p.derivative*(v-p.location))
	}

	l, h := s.points[i], s.points[i+1]
	span := float32(h.location - l.location)
	t := float32(v-l.location) / span
	p, q := l.value.at(x, y, z), h.value.at(x, y, z)
	a := float32(l.derivative*span) - (q - p)
	b := float32(-h.derivative*span) + (q - p)
	return mixV(t, p, q) + float32(float32(t*(1-t))*mixV(t, a, b))
}

// splineNode reads {"type": "spline"}.
func (b *Builder) splineNode(f fields, s *parseState) (node, error) {
	raw, ok := f["spline"]
	if !ok {
		return nil, fmt.Errorf("%w: without a spline", ErrUnsupported)
	}
	sp, err := b.readSpline(raw, s)
	if err != nil {
		return nil, err
	}
	if err := known(f, "spline"); err != nil {
		return nil, err
	}
	return sp, nil
}

// readSpline reads a spline: a number or an object with a coordinate and points.
func (b *Builder) readSpline(raw json.RawMessage, s *parseState) (*spline, error) {
	trimmed := trimSpace(raw)
	if len(trimmed) > 0 && (trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9')) {
		var v float64
		if err := json.Unmarshal(trimmed, &v); err != nil {
			return nil, fmt.Errorf("%w: a spline that is not a number: %v", ErrUnsupported, err)
		}
		fixed := float32(v)
		return &spline{fixed: &fixed}, nil
	}

	one := fields{}
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return nil, fmt.Errorf("%w: a spline: %v", ErrUnsupported, err)
	}
	coordinate, err := b.sub(one, "coordinate", s)
	if err != nil {
		return nil, err
	}
	delete(one, "coordinate")
	raw, ok := one["points"]
	if !ok {
		return nil, fmt.Errorf("%w: a spline without points", ErrUnsupported)
	}
	delete(one, "points")
	if err := known(one); err != nil {
		return nil, fmt.Errorf("a spline: %w", err)
	}

	var points []json.RawMessage
	if err := json.Unmarshal(raw, &points); err != nil {
		return nil, fmt.Errorf("%w: the points of a spline: %v", ErrUnsupported, err)
	}
	if len(points) == 0 {
		return nil, fmt.Errorf("%w: a spline without points", ErrUnsupported)
	}

	sp := &spline{coordinate: coordinate, points: make([]splinePoint, len(points))}
	for i, data := range points {
		point := fields{}
		if err := json.Unmarshal(data, &point); err != nil {
			return nil, fmt.Errorf("%w: a point of a spline: %v", ErrUnsupported, err)
		}
		location, err := number(point, "location")
		if err != nil {
			return nil, fmt.Errorf("the point %d of a spline: %w", i, err)
		}
		delete(point, "location")

		derivative, present, err := optNumber(point, "derivative")
		if err != nil {
			return nil, fmt.Errorf("the point %d of a spline: %w", i, err)
		}
		delete(point, "derivative")

		value, ok := point["value"]
		if !ok {
			return nil, fmt.Errorf("%w: a point of a spline without a value", ErrUnsupported)
		}
		delete(point, "value")
		if err := known(point); err != nil {
			return nil, fmt.Errorf("the point %d of a spline: %w", i, err)
		}
		if !present {
			derivative = 0
		}

		inner, err := b.readSpline(value, s)
		if err != nil {
			return nil, fmt.Errorf("the value %d of a spline: %w", i, err)
		}
		sp.points[i] = splinePoint{location: float32(location), derivative: float32(derivative), value: inner}
	}
	return sp, nil
}

// trimSpace drops the blank places in front of a JSON value.
func trimSpace(data json.RawMessage) json.RawMessage {
	for len(data) > 0 && (data[0] == ' ' || data[0] == '\t' || data[0] == '\n' || data[0] == '\r') {
		data = data[1:]
	}
	return data
}
