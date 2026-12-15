package helpers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

func RandomBytes(length int) ([]byte, error) {
	var bytes = make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return nil, err
	}
	return bytes, nil
}

func RandomHex(length int) (string, error) {
	var bytes, err = RandomBytes((length + 1) / 2)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func RandomBase64(length int) (string, error) {
	var bytes, err = RandomBytes((length + 1) / 2)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

func URLJoin(elem ...string) string {
	size := 0
	for _, e := range elem {
		size += len(e)
	}
	if size == 0 {
		return ""
	}
	buf := make([]byte, 0, size+len(elem)-1)
	for _, e := range elem {
		if len(buf) > 0 || e != "" {
			if len(buf) > 0 {
				buf = append(buf, '/')
			}
			buf = append(buf, strings.Trim(e, "/")...)
		}
	}
	return string(buf)
}

func Base64ToString(str string) (string, error) {
	var decodedBytes, err = base64.StdEncoding.DecodeString(str)
	if err != nil {
		return "", fmt.Errorf("decoding Base64 string: %w", err)
	}
	return string(decodedBytes), nil
}

func RandomFileName(original string, length int) (string, error) {
	if length <= 0 {
		length = 16
	}
	var hex string
	var err error
	if hex, err = RandomHex(length); err != nil {
		return hex, err
	}
	var ext string
	if dot := strings.LastIndex(original, "."); dot != -1 {
		ext = original[dot+1:]
		if len(ext) > 0 {
			ext = "." + ext
		}
	}
	return fmt.Sprintf("file_%d_%s%s", time.Now().Unix(), hex, ext), err
}

func TruncateString(str string, length int) string {
	var r = []rune(str)
	if len(r) <= length {
		return str
	}
	return string(r[:length])
}

func LimitWork(ctx context.Context, limit time.Duration, fn func(ctx context.Context) error) error {
	if limit != 0 {
		var cancel func()
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	var errCh = make(chan error, 1)
	go func() {
		defer close(errCh)
		errCh <- fn(ctx)
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}

func SafeWork(fn func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			switch e := p.(type) {
			case error:
				err = e
			case string:
				err = errors.New(e)
			default:
				err = fmt.Errorf("%v", e)
			}
		}
	}()
	return fn()
}

func FromPtr[T comparable](v *T) T {
	var i T
	if v == nil {
		return i
	}
	return *v
}

func ToPtrNonEmpty[T comparable](v T) *T {
	var d T
	if d == v {
		return nil
	}
	return &v
}

func WithDefaultPtr[T comparable](f *T, s T) T {
	if f != nil {
		return *f
	}
	return s
}

func WithDefault[T comparable](f T, s T) T {
	var d T
	if f != d {
		return f
	}
	return s
}

func FirstNonEmpty[T comparable](vs ...T) T {
	var d T
	for _, v := range vs {
		if v != d {
			return v
		}
	}
	return d
}
