package minireq

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

type MiniResponse struct {
	Request     *http.Request
	Response    *http.Response
	jsonCodec   JSONCodec
	bodyCache   []byte
	bodyErr     error
	rawDataOnce sync.Once
}

// Close Close response body
func (res *MiniResponse) Close() error {
	if res.Response == nil || res.Response.Body == nil {
		return nil
	}

	body := res.Response.Body
	res.Response.Body = nil

	if res.bodyCache != nil {
		return body.Close()
	}

	_, _ = io.Copy(io.Discard, body)
	return body.Close()
}

// RawData bytes data
func (res *MiniResponse) RawData() ([]byte, error) {
	res.rawDataOnce.Do(func() {
		if res.Response == nil || res.Response.Body == nil {
			res.bodyErr = fmt.Errorf("response or response body is nil")
			return
		}

		body := res.Response.Body
		defer func() {
			_ = body.Close()
			res.Response.Body = nil
		}()

		res.bodyCache, res.bodyErr = io.ReadAll(body)
	})

	return res.bodyCache, res.bodyErr
}

// RawJSONAs decodes the response JSON into T.
func (res *MiniResponse) RawJSONAs[T any]() (T, error) {
	var v T
	rawData, err := res.RawData()
	if err != nil {
		return v, err
	}
	return v, res.jsonCodec.Unmarshal(rawData, &v)
}

// RawJSON JSON data
func (res *MiniResponse) RawJSON() (any, error) {
	return res.RawJSONAs[any]()
}

// RawNumJSONAs decodes the response JSON into T while preserving numbers as json.Number.
func (res *MiniResponse) RawNumJSONAs[T any]() (T, error) {
	var v T
	rawData, err := res.RawData()
	if err != nil {
		return v, err
	}
	return v, res.jsonCodec.UnmarshalNumber(rawData, &v)
}

// RawNumJSON decodes the response JSON while preserving numbers as json.Number.
func (res *MiniResponse) RawNumJSON() (any, error) {
	return res.RawNumJSONAs[any]()
}

func (res *MiniResponse) ReadStream() (io.ReadCloser, error) {
	if res.bodyCache != nil {
		return io.NopCloser(bytes.NewReader(res.bodyCache)), nil
	}
	if res.Response == nil || res.Response.Body == nil {
		return nil, fmt.Errorf("response or response body is nil")
	}

	body := res.Response.Body
	res.Response.Body = nil
	return body, nil
}

func (res *MiniResponse) ReadSSE() (*SSEReader, error) {
	if res.bodyCache != nil {
		return NewSSEReader(io.NopCloser(bytes.NewReader(res.bodyCache))), nil
	}
	if res.Response == nil || res.Response.Body == nil {
		return nil, fmt.Errorf("response or response body is nil")
	}

	body := res.Response.Body
	res.Response.Body = nil
	return NewSSEReader(body), nil
}

// ReadNDJSON returns an NDJSONReader for reading newline-delimited JSON streams
func (res *MiniResponse) ReadNDJSON() (*NDJSONReader, error) {
	if res.bodyCache != nil {
		return &NDJSONReader{
			scanner: bufio.NewScanner(io.NopCloser(bytes.NewReader(res.bodyCache))),
			closer:  io.NopCloser(bytes.NewReader(res.bodyCache)),
			codec:   res.jsonCodec,
		}, nil
	}
	if res.Response == nil || res.Response.Body == nil {
		return nil, fmt.Errorf("response or response body is nil")
	}

	body := res.Response.Body
	res.Response.Body = nil
	return &NDJSONReader{
		scanner: bufio.NewScanner(body),
		closer:  body,
		codec:   res.jsonCodec,
	}, nil
}

// ReadStreamAuto automatically detects content type and returns SSEReader or NDJSONReader
// Returns (sseReader, nil, nil) for SSE, or (nil, ndjsonReader, nil) for NDJSON
func (res *MiniResponse) ReadStreamAuto() (*SSEReader, *NDJSONReader, error) {
	contentType := ""
	if res.Response != nil {
		contentType = res.Response.Header.Get("Content-Type")
	}

	if strings.Contains(contentType, "application/x-ndjson") ||
		strings.Contains(contentType, "application/jsonl") ||
		strings.Contains(contentType, "application/json-lines") {
		reader, err := res.ReadNDJSON()
		return nil, reader, err
	}

	// default to SSE
	reader, err := res.ReadSSE()
	return reader, nil, err
}

func (res *MiniResponse) StreamSSE(ctx context.Context, callback func(event SSEEvent) error) error {
	reader, err := res.ReadSSE()
	if err != nil {
		return err
	}
	defer reader.Close()

	for {
		event, err := reader.ReadEvent(ctx)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		if err := callback(*event); err != nil {
			return err
		}
	}
}

// StreamNDJSON iterates over NDJSON events and calls the callback for each one
func (res *MiniResponse) StreamNDJSON(ctx context.Context, callback func(event NDJSONEvent) error) error {
	reader, err := res.ReadNDJSON()
	if err != nil {
		return err
	}
	defer reader.Close()

	for {
		event, err := reader.ReadEvent(ctx)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		if err := callback(*event); err != nil {
			return err
		}
	}
}

// StreamNDJSONAs iterates over NDJSON events, unmarshals each into a new instance of T, and calls callback.
func (res *MiniResponse) StreamNDJSONAs[T any](ctx context.Context, callback func(item T) error) error {
	reader, err := res.ReadNDJSON()
	if err != nil {
		return err
	}
	defer reader.Close()

	for {
		event, err := reader.ReadEvent(ctx)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		var item T
		if err := res.jsonCodec.Unmarshal(event.Data, &item); err != nil {
			return fmt.Errorf("failed to unmarshal NDJSON: %w", err)
		}

		if err := callback(item); err != nil {
			return err
		}
	}
}
