package zerojson

import (
	"bytes"
	"errors"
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
// However, since String and Number can be arbitrarily long, when tokenizing
// with a limited buffer, those values may be broken down in multiple chunks
// too.
//
// Also, when processing an Object, the parser must keep track of whether
// it is processing a key or a value (both may be strings).

const (
	staticStackSize = 4

	trueTrail  = "rue"
	falseTrail = "alse"
	nullTrail  = "ull"

	// Code point 00 (NUL) is invalid in JSON, use it as eof marker
	eof = '\x00'
)

type stack struct {
	depth int

	// each uint64 can store 64 levels deep (1 bit is sufficient per level)
	static [staticStackSize]uint64

	// for very deeply-nested JSON, resort to allocation
	dynamic []uint64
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

	// set bit to 1 for Object, 0 for Array, by dividing the byte
	// by '{'. That is:
	// '{' / '{' == 1 ==> Object
	// '[' / '{' == 0 ==> Array
	bit := uint64(v / '{')

	if wordIndex < staticStackSize {
		s.static[wordIndex] |= bit << uint(bitIndex)
		return
	}

	wordIndex -= staticStackSize
	if wordIndex >= len(s.dynamic) {
		s.dynamic = append(s.dynamic, 0)
	}
	s.dynamic[wordIndex] |= bit << uint(bitIndex)
}

func (s *stack) pop() byte {
	s.depth--
	wordIndex := s.depth / 64
	bitIndex := s.depth % 64

	var word uint64
	if wordIndex < staticStackSize {
		word = s.static[wordIndex]
	} else {
		wordIndex -= staticStackSize
		word = s.dynamic[wordIndex]
	}
	if word&(1<<uint(bitIndex)) == 0 {
		return '['
	}
	return '{'
}

type parser struct {
	// immutable fields
	// input is the data to parse
	input []byte
	// emit is called for each parsed tokens with the type of token, the
	// value and an error if the token is bad token. If the function returns
	// an error, the parsing stops, otherwise it continues with the next
	// token.
	//
	// The type may be:
	// '{' : start of an object (v is '{')
	// '[' : start of an array (v is '[')
	// '"' : a string (v is the full string, with quotes)
	// '1' : a number (v is the full number)
	// 't' : true (v is the full literal)
	// 'f' : false (v is the full literal)
	// 'n' : null (v is the full literal)
	// '!' : bad token (v is the full bad token, e.g. an unclosed string
	//       will have a v from opening '"' to eof)
	//
	// The value v is a slice into the original input, it should not be
	// modified.
	emit func(offset int, typ byte, v []byte, err error) error

	// parser state
	cur    byte
	tok    byte // current token, '{', '[', '"', '1', 't', 'f', 'n'
	keyVal byte // when in an object, indicates if we're on key (':') or value (',')
	pos    int
	stack  stack
}

func (p *parser) parse() error {
	for p.cur != eof {
		p.skipWhitespace()

		var (
			typ byte
			val []byte
			err error
		)

		start := p.pos
		switch p.cur {
		case '{':
			p.stack.push(p.cur)
			p.advance()

			typ = '{'
			val = p.input[start:p.pos]

		case '[':
			p.stack.push(p.cur)
			p.advance()

			typ = '['
			val = p.input[start:p.pos]

		case '"':
			p.scanString()
			typ = '"'
			val = p.input[start:p.pos]

		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			p.scanNumber()
			typ = '1'
			val = p.input[start:p.pos]

		case 't':
			if e := p.scanTrue(); e != nil {
				typ = '!'
				err = e
			} else {
				typ = 't'
			}
			val = p.input[start:p.pos]

		case 'f':
			// false

		case 'n':
			// null

		default:
			err = errors.New("invalid character")
			typ = '!'
			val = p.input[start:p.pos]
			p.advance()
		}

		if e := p.emit(start, typ, val, err); e != nil {
			return e
		}
	}
	return nil
}

func (p *parser) scanTrue() error {
	if !bytes.HasPrefix(p.input[p.pos+1:], []byte(trueTrail)) {
		p.advance()
		return errors.New("nvalid character")
	}

	p.pos += len(trueTrail)
	p.advance()
	return nil
}

func (p *parser) advance() {
	if p.pos >= len(p.input)-1 {
		p.pos++
		p.cur = eof
		return
	}
	p.pos++
	p.cur = p.input[p.pos]
}

func (p *parser) skipWhitespace() {
	for p.cur == '\t' || p.cur == '\r' || p.cur == '\n' || p.cur == ' ' {
		p.advance()
	}
}
