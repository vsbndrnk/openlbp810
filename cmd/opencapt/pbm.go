package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
)

type pbmPage struct {
	width, height int
	raster        []byte
}

func readPBM(path string) (pbmPage, error) {
	file, err := os.Open(path)
	if err != nil {
		return pbmPage{}, err
	}
	defer file.Close()
	// Limit both the raster and any comments in its header.
	return parsePBM(io.LimitReader(file, 620*7040+65536))
}

func pbmSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\r', '\n', '\v', '\f':
		return true
	}
	return false
}

func pbmToken(r *bufio.Reader) (string, error) {
	var token []byte
	for {
		b, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if len(token) != 0 {
			if pbmSpace(b) {
				// Consume CRLF as a single header delimiter.
				if b == '\r' {
					if next, _ := r.Peek(1); len(next) == 1 && next[0] == '\n' {
						_, _ = r.Discard(1)
					}
				}
				return string(token), nil
			}
			if len(token) == 16 {
				return "", errors.New("PBM header token is too long")
			}
			token = append(token, b)
			continue
		}
		if b == '#' {
			for b != '\n' && b != '\r' {
				b, err = r.ReadByte()
				if err != nil {
					return "", err
				}
			}
		} else if !pbmSpace(b) {
			token = append(token, b)
		}
	}
}

func parsePBM(source io.Reader) (pbmPage, error) {
	r := bufio.NewReader(source)
	if magic, err := pbmToken(r); err != nil || magic != "P4" {
		return pbmPage{}, errors.New("expected a binary PBM (P4)")
	}
	w, err := pbmToken(r)
	if err != nil {
		return pbmPage{}, fmt.Errorf("PBM width: %w", err)
	}
	h, err := pbmToken(r)
	if err != nil {
		return pbmPage{}, fmt.Errorf("PBM height: %w", err)
	}
	width, werr := strconv.ParseUint(w, 10, 16)
	height, herr := strconv.ParseUint(h, 10, 16)
	if werr != nil || herr != nil || width == 0 || width > 4960 || width%8 != 0 || height == 0 || height > 7040 {
		return pbmPage{}, errors.New("expected byte-aligned width up to 4960 and height up to 7040")
	}
	raster := make([]byte, width/8*height)
	if _, err := io.ReadFull(r, raster); err != nil {
		return pbmPage{}, fmt.Errorf("incomplete PBM raster: %w", err)
	}
	if _, err := r.ReadByte(); err != io.EOF {
		if err != nil {
			return pbmPage{}, err
		}
		return pbmPage{}, errors.New("expected exactly one PBM image")
	}
	return pbmPage{int(width), int(height), raster}, nil
}
