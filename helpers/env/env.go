package env

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	charEqual       = '='
	charComment     = '#'
	charSingleQuote = '\''
	charDoubleQuote = '"'
)

var exportPrefix = []byte("export")

func Load(path string) error {
	var file *os.File
	var err error
	if file, err = os.Open(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("load env file %s: %w", path, err)
	}
	defer file.Close()
	var environ = os.Environ()
	var currentEnv = make(map[string]struct{}, len(environ))
	for _, raw := range environ {
		var i = strings.IndexByte(raw, charEqual)
		if i <= 0 {
			continue
		}
		currentEnv[raw[:i]] = struct{}{}
	}
	var scanner = bufio.NewScanner(file)
	for scanner.Scan() {
		var line = scanner.Bytes()
		if len(line) == 0 || line[0] == charComment {
			continue
		}
		if bytes.HasPrefix(line, exportPrefix) {
			var rest = line[len(exportPrefix):]
			if len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
				line = bytes.TrimSpace(rest)
				if len(line) == 0 {
					continue
				}
			}
		}
		var i = bytes.IndexByte(line, charEqual)
		if i <= 0 {
			continue
		}
		var key = string(bytes.TrimSpace(line[:i]))
		if _, ok := currentEnv[key]; ok {
			continue
		}
		var value = bytes.TrimSpace(line[i+1:])
		i = indexCloseQuote(value)
		if i != -1 {
			var quote = value[0]
			value = value[1:i]
			if quote == charDoubleQuote {
				value = unescapeDoubleQuoted(value)
			}
		} else {
			i = indexComment(value)
			if i != -1 {
				value = bytes.TrimSpace(value[:i])
			}
		}
		os.Setenv(key, string(value))
	}
	if err = scanner.Err(); err != nil {
		return fmt.Errorf("scan env file %s: %w", path, err)
	}
	return nil
}

func indexComment(content []byte) int {
	if len(content) == 0 {
		return -1
	}
	var n = 0
	for n < len(content) {
		var char = content[n]
		switch char {
		case '\\':
			n += 2
		case charComment:
			if n > 0 && (content[n-1] == ' ' || content[n-1] == '\t') {
				return n
			}
			n++
		default:
			n++
		}
	}
	return -1
}

func indexCloseQuote(content []byte) int {
	if len(content) == 0 {
		return -1
	}
	var quote = content[0]
	if !isQuote(quote) {
		return -1
	}
	var allowedEscape = quote == charDoubleQuote
	var n = 1
	for n < len(content) {
		var char = content[n]
		switch char {
		case '\\':
			if allowedEscape {
				n += 2
			} else {
				n++
			}
		case quote:
			return n
		default:
			n++
		}
	}
	return -1
}

func unescapeDoubleQuoted(content []byte) []byte {
	if bytes.IndexByte(content, '\\') == -1 {
		return content
	}
	var out = make([]byte, 0, len(content))
	var n = 0
	for n < len(content) {
		var char = content[n]
		if char != '\\' {
			out = append(out, char)
			n++
			continue
		}
		if n+1 >= len(content) {
			out = append(out, char)
			break
		}
		n++
		var next = content[n]
		switch next {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case '\\':
			out = append(out, '\\')
		case '"':
			out = append(out, '"')
		default:
			out = append(out, '\\', next)
		}
		n++
	}
	return out
}

func isQuote(char byte) bool {
	return char == charSingleQuote || char == charDoubleQuote
}

func ParseString(name string) string {
	return os.Getenv(name)
}

func ParseSlice(name string) []string {
	var slice = strings.Split(os.Getenv(name), ",")
	var n = 0
	for i := range slice {
		var trimmed = strings.TrimSpace(slice[i])
		if len(trimmed) > 0 {
			slice[n] = trimmed
			n++
		}
	}
	slice = slice[:n]
	return slice
}

func ParseInt(name string) *int {
	var res, err = strconv.Atoi(os.Getenv(name))
	if err != nil {
		return nil
	}
	return &res
}

func ParseDouble(name string) *float64 {
	var res, err = strconv.ParseFloat(os.Getenv(name), 64)
	if err != nil {
		return nil
	}
	return &res

}

func ParseBool(name string) *bool {
	var res, err = strconv.ParseBool(os.Getenv(name))
	if err != nil {
		return nil
	}
	return &res
}

func ParseDuration(name string) *time.Duration {
	var res, err = time.ParseDuration(os.Getenv(name))
	if err != nil {
		return nil
	}
	return &res
}

func NewPrefixer(prefix string) func(name string) string {
	return func(name string) string {
		return prefix + name
	}
}
