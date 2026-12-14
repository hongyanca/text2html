package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

type rtfState struct {
	skip bool
	uc   int
}

func rtfText(data []byte) (string, error) {
	if !strings.HasPrefix(string(data), `{\rtf`) {
		return "", fmt.Errorf("invalid RTF document")
	}
	var out strings.Builder
	stack := []rtfState{{uc: 1}}
	fallback := 0
	var high rune
	emit := func(r rune) {
		if high != 0 {
			if r >= 0xdc00 && r <= 0xdfff {
				out.WriteRune(utf16.DecodeRune(high, r))
				high = 0
				return
			}
			out.WriteRune('\ufffd')
			high = 0
		}
		if r >= 0xd800 && r <= 0xdbff {
			high = r
		} else {
			out.WriteRune(r)
		}
	}
	for i := 0; i < len(data); {
		c := data[i]
		i++
		st := &stack[len(stack)-1]
		switch c {
		case '{':
			stack = append(stack, *st)
		case '}':
			if len(stack) == 1 {
				return "", fmt.Errorf("invalid RTF groups")
			}
			stack = stack[:len(stack)-1]
		case '\r', '\n':
		case '\\':
			if i >= len(data) {
				return "", fmt.Errorf("invalid RTF escape")
			}
			c = data[i]
			i++
			if c == '\'' {
				if i+2 > len(data) {
					return "", fmt.Errorf("invalid RTF hex escape")
				}
				n, err := strconv.ParseUint(string(data[i:i+2]), 16, 8)
				if err != nil {
					return "", err
				}
				i += 2
				if fallback > 0 {
					fallback--
				} else if !st.skip {
					emit([]rune(decodeText([]byte{byte(n)}))[0])
				}
				continue
			}
			if c == '*' {
				st.skip = true
				continue
			}
			if c == '\\' || c == '{' || c == '}' {
				if fallback > 0 {
					fallback--
				} else if !st.skip {
					emit(rune(c))
				}
				continue
			}
			if c < 'a' || c > 'z' {
				if !st.skip && c == '~' {
					emit(' ')
				}
				continue
			}
			start := i - 1
			for i < len(data) && data[i] >= 'a' && data[i] <= 'z' {
				i++
			}
			word := string(data[start:i])
			start = i
			if i < len(data) && data[i] == '-' {
				i++
			}
			for i < len(data) && data[i] >= '0' && data[i] <= '9' {
				i++
			}
			n, _ := strconv.Atoi(string(data[start:i]))
			if i < len(data) && data[i] == ' ' {
				i++
			}
			switch word {
			case "fonttbl", "colortbl", "stylesheet", "info", "pict", "object", "header", "footer", "filetbl", "listtable", "listoverridetable":
				st.skip = true
			case "uc":
				st.uc = n
			case "u":
				if !st.skip {
					emit(rune(uint16(n)))
					fallback = st.uc
				}
			case "par":
				if !st.skip {
					out.WriteString("\n\n")
				}
			case "line":
				if !st.skip {
					out.WriteByte('\n')
				}
			case "tab":
				if !st.skip {
					out.WriteByte('\t')
				}
			case "bin":
				if n < 0 || i+n > len(data) {
					return "", fmt.Errorf("invalid RTF binary data")
				}
				i += n
			}
		default:
			if fallback > 0 {
				fallback--
			} else if !st.skip {
				if c < 128 {
					emit(rune(c))
				} else {
					emit([]rune(decodeText([]byte{c}))[0])
				}
			}
		}
	}
	if len(stack) != 1 {
		return "", fmt.Errorf("invalid RTF groups")
	}
	if high != 0 {
		out.WriteRune('\ufffd')
	}
	return out.String(), nil
}
