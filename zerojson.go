package zerojson

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
)

// errorString allows a string constant to be an error.
type errorString string

func (e errorString) Error() string {
	return string(e)
}

const (
	// ErrIncompleteValue is the error representing an incomplete true, false or
	// null token, an unclosed string, object or array, or an incomplete number.
	ErrIncompleteValue errorString = "incomplete value"

	// ErrInvalidCodePoint is the error representing an invalid code point. This is
	// any code point disallowed in the JSON grammar (e.g. "!" outside a string value),
	// as well as an unescaped code point that is only allowed in escaped form within
	// a string (quotation mark U+0022, reverse solidus U+005C, and the control characters
	// U+0000 to U+001F).
	ErrInvalidCodePoint errorString = "invalid code point"

	// ErrIncompleteHexEsc is the error representing an invalid \uXXXX hexadecimal
	// escape sequence in a string value.
	ErrIncompleteHexEsc errorString = "incomplete hexadecimal escape sequence"
)

// JSON supports 7 different values:
//
// - Object, starting with '{'
// - Array, starting with '['
// - String, starting with '"'
// - Number, starting with '-' or [0-9]
// - True, starting with 't'
// - False, starting with 'f'
// - Null, starting with 'n'
//
// Of those, Object and Array can nest and as such require a stack.
// Also, when processing an Object, the parser must keep track of whether
// it is processing a key or a value (both may be strings).

const (
	staticStackSize = 4

	trueTrail  = "rue"
	falseTrail = "alse"
	nullTrail  = "ull"
)

type stack struct {
	depth int
	cur   byte

	// each uint64 can store 64 levels deep (1 bit is sufficient per level)
	static [staticStackSize]uint64
	// for very deeply-nested JSON, resort to allocation
	dynamic []uint64
}

func (s *stack) reset() {
	s.depth = 0
	s.cur = 0
	s.dynamic = nil
}

// It is expected that v is either '{' or '['. Behaviour is undefined
// if a different value is provided.
func (s *stack) push(v byte) {
	// depth 0 means nothing pushed on the stack, so to find the bit
	// index we need to get depth *before* incrementing it, and then
	// module 64 as each uint64 has 64 bits.
	wordIndex := s.depth / 64
	bitIndex := s.depth % 64
	s.depth++
	s.cur = v

	if wordIndex < staticStackSize {
		s.static[wordIndex] = setBitFns[v](uint(bitIndex), s.static[wordIndex])
		return
	}

	wordIndex -= staticStackSize
	if wordIndex >= len(s.dynamic) {
		if wordIndex > len(s.dynamic) {
			panic("stack wordIndex jumped ahead")
		}
		s.dynamic = append(s.dynamic, 0)
	}
	s.dynamic[wordIndex] = setBitFns[v](uint(bitIndex), s.dynamic[wordIndex])
}

func setBit(at uint, word uint64) uint64 {
	return word | 1<<at
}

func unsetBit(at uint, word uint64) uint64 {
	return word &^ (1 << at)
}

var setBitFns = [...]func(uint, uint64) uint64{
	'[': unsetBit,
	'{': setBit,
}

func (s *stack) peek() byte {
	if s.cur > 0 || s.depth == 0 {
		return s.cur
	}

	ix := s.depth - 1
	wordIndex := ix / 64
	bitIndex := ix % 64

	var word uint64
	if wordIndex < staticStackSize {
		word = s.static[wordIndex]
	} else {
		wordIndex -= staticStackSize
		word = s.dynamic[wordIndex]
	}
	if word&(1<<uint(bitIndex)) == 0 {
		s.cur = '['
	} else {
		s.cur = '{'
	}
	return s.cur
}

func (s *stack) pop() byte {
	b := s.peek()
	s.depth--
	if s.depth < 0 {
		panic("negative stack depth")
	}
	s.cur = 0 // unset, will need to be read on peek
	return b
}

// TODO: support streaming the value, so use an io.Reader and buffer it, and emit
// the values with a JSON pointer indicating its path. The value can then be decoded
// to a Go value using Value.Int/Uint/..., Value.Bool, Value.Null or Value.String.
// Does not support json.Unmarshaler/json.TextDecoder because that requires loading
// the full value in memory, incompatible with the streaming support.

const (
	minBufSize     = 128
	defaultBufSize = 4096
	initPathSize   = 512
)

func newParser(r io.Reader) *parser {
	return newParserSize(r, defaultBufSize)
}

func newParserSize(r io.Reader, sz int) *parser {
	if sz < minBufSize {
		sz = minBufSize
	}
	br := bufio.NewReaderSize(r, sz)
	return &parser{
		sz:    sz,
		br:    br,
		value: make([]byte, 0, sz),
		path:  make([]byte, 0, initPathSize),
	}
}

type parser struct {
	// immutable fields

	// br is the buffered reader to stream input from
	sz    int
	br    *bufio.Reader
	value []byte // capped to its capacity, emit as chunks beyond that
	path  []byte // the json pointer value, grows as needed

	// emit is called for each parsed tokens with the type of token, the
	// value and an error if the token is an invalid token. If the function returns
	// an error, the parsing stops, otherwise it continues with the next
	// token.
	//
	// The type may be:
	// '{' : start of an object (v is '{')
	// '[' : start of an array (v is '[')
	// '}' : end of an object (v is '}')
	// ']' : end of an array (v is ']')
	// '"' : a string (v is the full string, with quotes)
	// '1' : a number (v is the full number)
	// 't' : true (v is the full literal)
	// 'f' : false (v is the full literal)
	// 'n' : null (v is the full literal)
	// other : unknown or eof, only provided with a non-nil err

	// parser state
	cur   byte // current byte
	err   error
	allow byte // '\x00'=any value, '<'=key, '>'=value, ':'=colon, ','=comma or ']' or '}'
	stack stack
	debug bool
}

// Buffered returns a reader of the data remaining in the parser's buffer. The
// reader is valid until the next call to Parse.
func (p *parser) Buffered() io.Reader {
	n := p.br.Buffered()
	b, _ := p.br.Peek(n)
	return bytes.NewReader(b)
}

func (p *parser) Reset(r io.Reader) {
	p.err = nil
	p.cur = 0
	p.br.Reset(r)
}

func (p *parser) Parse(decodeFn func() error) error {
	// initialize the state for every value parsed
	p.value = p.value[:0]
	p.path = p.path[:0]
	p.stack.reset()
	p.allow = 0
	if p.err == nil && p.cur == 0 {
		// advance to first byte
		// TODO: can be an error, if the reader has NUL bytes in the stream
		p.advance()
	}

	// a parser in error always returns that error (until it is Reset)
loop:
	for p.err == nil {
		p.skipWhitespace()

		typ := p.cur
		p.advance()

		if p.debug {
			peek := p.stack.peek()
			fmt.Printf("stack=%c [%d : %b] ; allow=%c ; atEOF=%t ; char=%c\n", peek, p.stack.depth, p.stack.static[0], p.allow, p.eof(), typ)
		}

		switch p.allow {
		case ':':
			if typ == ':' {
				p.allow = '>'
				continue
			}
			if p.eof() {
				p.err = io.ErrUnexpectedEOF
				break loop
			}
			p.err = ErrInvalidCodePoint

		case ',':
			closing := p.stack.peek() + 2 // turn '[' or '{' to ']' or '}'
			if typ == ',' {
				// expect another value in array or another key in object
				if closing == '}' {
					p.allow = '<'
				} else {
					p.allow = '>'
				}
				continue
			}

			if typ == closing {
				p.stack.pop()
				peek := p.stack.peek()
				switch peek {
				case '{', '[':
					p.allow = ','
				default:
					p.allow = 0
				}
			} else {
				if p.eof() {
					p.err = io.ErrUnexpectedEOF
					break loop
				}
				p.err = ErrInvalidCodePoint
			}

		case '<':
			// key expected, must be a string or a closing object
			switch typ {
			case '"':
				p.scanString()
				p.allow = ':'
			case '}':
				p.stack.pop()
				peek := p.stack.peek()
				switch peek {
				case '{', '[':
					p.allow = ','
				default:
					p.allow = 0
				}

			default:
				if p.eof() {
					p.err = io.ErrUnexpectedEOF
					break loop
				}
				p.err = ErrInvalidCodePoint
			}

		default:
			allow := p.allow
			if allow == '>' {
				p.allow = ','

				// special case for '>', if inside an array, can be a ']'
				if inside := p.stack.peek(); inside == '[' && typ == ']' {
					p.stack.pop()
					peek := p.stack.peek()
					switch peek {
					case '{', '[':
						p.allow = ','
					default:
						p.allow = 0
					}
					break
				}
			}

			switch typ {
			case '{':
				p.stack.push(typ)
				p.allow = '<'
			case '[':
				p.stack.push(typ)
				p.allow = '>'
			case '"':
				p.scanString()
			case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
				first := typ
				typ = '1'
				p.scanNumber(first)
			case 't':
				p.scanToken(trueTrail)
			case 'f':
				p.scanToken(falseTrail)
			case 'n':
				p.scanToken(nullTrail)

			default:
				if p.eof() {
					if allow == '>' {
						p.err = io.ErrUnexpectedEOF
					}
					break loop
				}
				p.err = ErrInvalidCodePoint
			}
		}
	}

	// TODO: return io.EOF if it did not parse a value, otherwise return nil when
	// it encounters io.EOF but did result in a value being parsed (and io.EOF
	// will be returned only on the next call).
	if p.err == io.EOF {
		return nil
	}
	return p.err
}

func (p *parser) scanNumber(first byte) {
	// if first == '-', the next char must be 0-9
	if first == '-' {
		if '0' <= p.cur && p.cur <= '9' {
			first = p.cur
			p.advance()
		} else {
			p.err = ErrIncompleteValue
			return
		}
	}

	// if first digit is not '0', scan any subsequent digits
	if first != '0' {
		for '0' <= p.cur && p.cur <= '9' {
			p.advance()
		}
	}

	// scan any fractional digit
	if p.cur == '.' {
		var digitSeen bool
		p.advance()
		for '0' <= p.cur && p.cur <= '9' {
			digitSeen = true
			p.advance()
		}
		if !digitSeen {
			p.err = ErrIncompleteValue
			return
		}
	}

	// scan any exponent
	if p.cur == 'e' || p.cur == 'E' {
		p.advance()
		if p.cur == '+' || p.cur == '-' {
			p.advance()
		}

		var digitSeen bool
		for '0' <= p.cur && p.cur <= '9' {
			digitSeen = true
			p.advance()
		}
		if !digitSeen {
			p.err = ErrIncompleteValue
			return
		}
	}
}

func (p *parser) scanString() {
	for p.cur != '"' && p.err == nil {
		switch {
		case p.cur == '\\':
			p.advance()
			p.scanEscape()
		case p.eof():
			p.err = ErrIncompleteValue
		case p.cur < 0x20:
			// TODO: and the DEL control char?
			p.err = ErrIncompleteValue
		default:
			p.advance()
		}
	}
	// advance past the closing '"'
	p.advance()
}

func (p *parser) scanEscape() {
	switch p.cur {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		p.advance()

	case 'u':
		p.advance()
		p.scanFourHex()

	default:
		// invalid escape
		p.err = ErrIncompleteValue
	}
}

func (p *parser) scanFourHex() {
	for i := 0; i < 4; i++ {
		switch {
		case '0' <= p.cur && p.cur <= '9':
		case 'a' <= p.cur && p.cur <= 'f':
		case 'A' <= p.cur && p.cur <= 'F':
		default:
			p.err = ErrIncompleteHexEsc
			return
		}
		p.advance()
	}
}

func (p *parser) scanToken(trail string) {
	for _, b := range []byte(trail) {
		if p.cur != b {
			p.err = ErrIncompleteValue
			return
		}
		p.advance()
	}
}

func (p *parser) eof() bool {
	return p.cur == 0 && p.err == io.EOF
}

func (p *parser) advance() {
	if p.err != nil {
		return
	}

	b, err := p.br.ReadByte()
	if err != nil {
		p.cur = 0
		p.err = err
		return
	}
	p.cur = b
}

func (p *parser) skipWhitespace() {
	//if n := p.br.Buffered(); n > 0 {
	//	// unread the current byte so that it too gets returned by Peek
	//	if err := p.br.UnreadByte(); err != nil {
	//		panic("unread byte failed: " + err.Error())
	//	}

	//	b, _ := p.br.Peek(n) // cannot fail
	//	tb := bytes.TrimLeft(b, "\t\r\n ")
	//	if n1, n2 := len(b), len(tb); n2 < n1 {
	//		// it did remove some whitespace, discard those bytes
	//		if _, err := p.br.Discard(n1 - n2); err != nil {
	//			panic("discard bytes failed: " + err.Error())
	//		}
	//		// advance to the next byte, which may or may not be other whitespace (if n2 == 0)
	//		p.advance()
	//	}
	//}

	for bytes.ContainsAny([]byte{p.cur}, "\t\r\n ") {
		p.advance()
	}
}
