package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	rasterWidth     = 4960
	rasterHeight    = 7040
	maxIPPPageCount = 32
)

func decodePWG(r *bufio.Reader) ([]pbmPage, error) {
	var magic [4]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil || string(magic[:]) != "RaS2" {
		return nil, errors.New("expected PWG Raster sync word")
	}
	var pages []pbmPage
	for {
		var header [1796]byte
		_, err := io.ReadFull(r, header[:])
		if err == io.EOF && len(pages) > 0 {
			return pages, nil
		}
		if err != nil {
			return nil, fmt.Errorf("PWG page header: %w", err)
		}
		if len(pages) == maxIPPPageCount {
			return nil, fmt.Errorf("maximum %d pages per job", maxIPPPageCount)
		}
		page, err := decodePWGPage(r, header[:])
		if err != nil {
			return nil, fmt.Errorf("PWG page %d: %w", len(pages)+1, err)
		}
		pages = append(pages, page)
	}
}

func decodePWGPage(r *bufio.Reader, h []byte) (pbmPage, error) {
	field := func(off int) int { return int(binary.BigEndian.Uint32(h[off:])) }
	xDPI, yDPI := field(276), field(280)
	w, height := field(372), field(376)
	bits, pixelBits, rowBytes := field(384), field(388), field(392)
	order, space := field(396), field(400)
	if xDPI != 600 || yDPI != 600 || w < 1 || w > 5000 || height < 1 || height > 7100 || order != 0 {
		return pbmPage{}, fmt.Errorf("unsupported raster geometry %dx%d at %dx%d dpi, order %d", w, height, xDPI, yDPI, order)
	}
	if !((bits == 1 && pixelBits == 1 && (space == 3 || space == 18)) ||
		(bits == 8 && ((pixelBits == 8 && space == 18) || (pixelBits == 24 && space == 19)))) {
		return pbmPage{}, fmt.Errorf("unsupported raster color space %d, %d bits per pixel", space, pixelBits)
	}
	if rowBytes != (w*pixelBits+7)/8 {
		return pbmPage{}, errors.New("invalid PWG row stride")
	}
	unit := max(1, pixelBits/8)
	row := make([]byte, rowBytes)
	const stride = rasterWidth / 8
	raster := make([]byte, stride*rasterHeight)
	for y := 0; y < height; {
		repeat, err := r.ReadByte()
		if err != nil {
			return pbmPage{}, err
		}
		rows := int(repeat) + 1
		if rows > height-y {
			return pbmPage{}, errors.New("PWG row repeat exceeds page")
		}
		for offset := 0; offset < rowBytes; {
			code, err := r.ReadByte()
			if err != nil {
				return pbmPage{}, err
			}
			if code == 128 {
				return pbmPage{}, errors.New("reserved PWG run code")
			}
			n := (int(code) + 1) * unit
			if code > 128 {
				n = (257 - int(code)) * unit
			}
			if n > rowBytes-offset {
				return pbmPage{}, errors.New("PWG run exceeds row")
			}
			dest := row[offset : offset+n]
			read := n
			if code < 128 {
				read = unit
			}
			if _, err = io.ReadFull(r, dest[:read]); err != nil {
				return pbmPage{}, err
			}
			for j := read; j < n; j++ {
				dest[j] = dest[j%unit]
			}
			offset += n
		}
		for end := y + rows; y < end; y++ {
			destY := y + (rasterHeight-height)/2
			if destY >= 0 && destY < rasterHeight {
				monoPWGRow(raster[destY*stride:(destY+1)*stride], row, w, pixelBits, space, destY)
			}
		}
	}
	return pbmPage{rasterWidth, rasterHeight, raster}, nil
}

func monoPWGRow(dest, row []byte, width, bits, space, y int) {
	// A 4x4 ordered dither preserves basic grayscale and photo detail.
	matrix := [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	shift := (rasterWidth - width) / 2
	for x := max(0, -shift); x < min(width, rasterWidth-shift); x++ {
		dx := x + shift
		var black bool
		switch bits {
		case 1:
			bit := row[x/8]&(0x80>>(x%8)) != 0
			black = bit == (space == 3)
		case 8:
			black = int(row[x]) < matrix[y%4][dx%4]*16+8
		case 24:
			i := x * 3
			gray := (77*int(row[i]) + 150*int(row[i+1]) + 29*int(row[i+2])) / 256
			black = gray < matrix[y%4][dx%4]*16+8
		}
		if black {
			dest[dx/8] |= 0x80 >> (dx % 8)
		}
	}
}
