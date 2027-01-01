package tinyasr

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// SampleRate is the only rate TinyASR takes: 16 kHz mono.
const SampleRate = 16000

// ReadWAV reads a 16 kHz mono 16-bit PCM WAV file as samples in [-1, 1].
// Convert anything else first, for example with
// "afconvert -f WAVE -d LEI16@16000 -c 1 in.aiff out.wav" or
// "ffmpeg -i in.m4a -ar 16000 -ac 1 out.wav".
func ReadWAV(r io.Reader) ([]float32, error) {
	var header [12]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, fmt.Errorf("wav: %w", err)
	}
	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		return nil, errors.New("wav: not a RIFF WAVE file")
	}
	formatSeen := false
	for {
		var chunk [8]byte
		if _, err := io.ReadFull(r, chunk[:]); err != nil {
			return nil, errors.New("wav: no data chunk")
		}
		id, size := string(chunk[0:4]), int64(binary.LittleEndian.Uint32(chunk[4:8]))
		switch id {
		case "fmt ":
			body := make([]byte, size)
			if _, err := io.ReadFull(r, body); err != nil || size < 16 {
				return nil, errors.New("wav: short fmt chunk")
			}
			format := binary.LittleEndian.Uint16(body[0:2])
			channels := binary.LittleEndian.Uint16(body[2:4])
			rate := binary.LittleEndian.Uint32(body[4:8])
			bits := binary.LittleEndian.Uint16(body[14:16])
			if format != 1 || channels != 1 || rate != SampleRate || bits != 16 {
				return nil, fmt.Errorf("wav: need 16 kHz mono 16-bit PCM, got format %d, %d channels, %d Hz, %d bits",
					format, channels, rate, bits)
			}
			formatSeen = true
		case "data":
			if !formatSeen {
				return nil, errors.New("wav: data before fmt")
			}
			body := make([]byte, size)
			n, err := io.ReadFull(r, body)
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
				return nil, fmt.Errorf("wav: %w", err)
			}
			return Samples(body[:n]), nil
		default:
			if _, err := io.CopyN(io.Discard, r, size+size%2); err != nil {
				return nil, errors.New("wav: no data chunk")
			}
		}
		if size%2 == 1 && id == "fmt " {
			if _, err := io.CopyN(io.Discard, r, 1); err != nil {
				return nil, errors.New("wav: no data chunk")
			}
		}
	}
}

// Samples turns little-endian 16-bit PCM into samples in [-1, 1].
func Samples(pcm16 []byte) []float32 {
	out := make([]float32, len(pcm16)/2)
	for i := range out {
		out[i] = float32(int16(binary.LittleEndian.Uint16(pcm16[2*i:]))) / 32768
	}
	return out
}
