package main

import (
	"encoding/binary"
	"math"
)

var cues = map[string][]float64{
	"saved":   {660, 880},
	"known":   {520, 520},
	"right":   {784, 988},
	"wrong":   {440, 330, 330},
	"arrived": {660, 784, 988},
	"done":    {660, 784, 988, 1318},
}

func cueWave(notes []float64) []byte {
	const rate, length, step = 22050, 0.15, 0.13
	n := int((step*float64(len(notes)-1) + length + 0.02) * rate)
	data := make([]byte, 44+n*2)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], rate)
	binary.LittleEndian.PutUint32(data[28:], rate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(n*2))
	for i := 0; i < n; i++ {
		tone := 0.0
		for k, f := range notes {
			x := float64(i)/rate - float64(k)*step
			if x < 0 || x > length {
				continue
			}
			envelope := math.Min(1, x/0.01) * math.Min(1, (length-x)/0.05)
			tone += 0.2 * envelope * (0.85*math.Sin(2*math.Pi*f*x) + 0.15*math.Sin(4*math.Pi*f*x))
		}
		binary.LittleEndian.PutUint16(data[44+2*i:], uint16(int16(tone*32767)))
	}
	return data
}
