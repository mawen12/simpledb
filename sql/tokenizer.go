package sql

import (
	"errors"
	"io"
	"strconv"
	"strings"
)

type tokenType uint16

const (
	// (
	TokenLeftParen tokenType = iota
	// )
	TokenRightParen
	// ;
	TokenSemicolon
	// ,
	TokenComma
	// *
	TokenStar
	// 当读取到原字符串末尾时返回
	TokenEOF
	// =
	TokenEqual
	// !
	TokenBang
	// <
	TokenLess
	// >
	TokenGreater
	// !=
	TokenBangEqual
	// ==
	TokenEqualEqual
	// <=
	TokenLessEqual
	// >=
	TokenGreaterEqual

	// 单引号中的内容
	TokenString
	//
	TokenNumber

	TokenIdentifier

	// keyword tokens
	keywordTokens

	// ######## 以下属于 Identifier 的范畴
	// create
	TokenCreate
	// from
	TokenFrom
	// delete
	TokenDelete
	// index
	TokenIndex
	// insert
	TokenInsert
	// into
	TokenInto
	// select
	TokenSelect
	// update
	TokenUpdate
	// where
	TokenWhere
	// order by
	TokenOrderBy

	// begin
	TokenBegin
	// commit
	TokenCommit
	// rollback
	TokenRollback

	// and
	TokenAnd
	// values
	TokenValues
	// set
	TokenSet
	// table
	TokenTable
	// text
	TokenText
	// varchar
	TokenVarchar
	// int
	TokenInt
	// view
	TokenView
	// as
	TokenAs
	// on
	TokenOn
)

// Token 返回的是字符串的视图,类似于 slice 相对 Array
type Token struct {
	TokenType tokenType
	start     int
	// TODO fix length
	lenght int
	line   int
}

// 分词器,将字符串拆分为基本单元
type tokenizer struct {
	// 待分词的字符串
	src string
	// 当前非空格(' ', '\t', '\r', '--')Token的起始位置
	// 每次调用 nextToken 时会更新
	start int
	// 当前读取的位置
	current int
	// 统计该字符串的合法行数,排除空格部分的换行,每当读到 \n 时 +1
	line int
}

func newTokenizer(src string) *tokenizer {
	src = strings.ToLower(src)
	return &tokenizer{
		src: src,
	}
}

func Tokenize(src string) ([]Token, error) {
	t := newTokenizer(src)
	return t.tokenise()
}

func (t *tokenizer) tokenise() ([]Token, error) {
	var tokens []Token

	for {
		tkn, err := t.nextToken()
		if err == io.EOF {
			break
		}

		if err != nil {
			return nil, err
		}

		tokens = append(tokens, tkn)
	}

	return tokens, nil
}

// tokenToString 读取 src[tkn.start, tkn.start+tkn.lenght] 之间的内容
func tokenToString(src string, tkn Token) string {
	return src[tkn.start : tkn.start+tkn.lenght]
}

func tokenToIntVal(src string, tkn Token) (int, error) {
	if tkn.TokenType != TokenNumber {
		return 0, ErrInvalidSyntax
	}

	sv := tokenToString(src, tkn)
	return strconv.Atoi(sv)
}

// nextToken 返回读取到的下一个 Token,此时会重置 start 为 Token 的起始位置
func (t *tokenizer) nextToken() (Token, error) {
	t.skipWhitespace()
	t.start = t.current

	if t.isAtEnd() {
		return t.makeToken(TokenEOF), io.EOF
	}

	b := t.advance()

	switch b { // 分为符号和其他
	case '(':
		return t.makeToken(TokenLeftParen), nil
	case ')':
		return t.makeToken(TokenRightParen), nil
	case ';':
		return t.makeToken(TokenSemicolon), nil
	case ',':
		return t.makeToken(TokenComma), nil
	// two chars token
	case '!':
		if t.match('=') { // !=
			return t.makeToken(TokenBangEqual), nil
		}
		return t.makeToken(TokenBang), nil

	case '=':
		if t.match('=') { // ==
			return t.makeToken(TokenEqualEqual), nil
		}
		return t.makeToken(TokenEqual), nil

	case '<':
		if t.match('=') { // <=
			return t.makeToken(TokenLessEqual), nil
		}
		return t.makeToken(TokenGreater), nil

	case '>':
		if t.match('=') { // >=
			return t.makeToken(TokenGreaterEqual), nil
		}
		return t.makeToken(TokenLessEqual), nil
	case '*':
		return t.makeToken(TokenStar), nil
	case '\'': // ' 被认为字符串的开始
		return t.string()
	case '\n': // 空格
		t.line++
		t.advance()

	default:
		if isAlpha(b) { // 字母
			return t.identifier()
		}

		if isDigit(b) { // 数字
			return t.number()
		}
	}

	return Token{}, errors.New("unexpected character")
}

// skipWhitespace 跳过 ' ', '\t', '\r', '--' 比较特殊,到该行结束
func (t *tokenizer) skipWhitespace() {
	for {
		c := t.peek()
		switch c {
		case ' ', '\r', '\t':
			t.advance()
		// sql comments:
		// eat the comment texts
		case '-':
			if t.peekNext() == '-' { // 处理 -- 的情况,视作注释,需要忽略该行之后的所有内容,直到读取到下一行
				for t.peek() != '\n' && !t.isAtEnd() {
					t.advance()
				}
			} else {
				return
			}
		default:
			return
		}
	}
}

func (t *tokenizer) match(b byte) bool {
	if t.isAtEnd() {
		return false
	}
	if t.src[t.current] != b {
		return false
	}

	t.current++
	return true
}

func (t *tokenizer) isAtEnd() bool {
	return t.current == len(t.src)
}

func (t *tokenizer) makeToken(typ tokenType) Token {
	return Token{
		TokenType: typ,
		start:     t.start,
		lenght:    t.current - t.start,
		line:      t.line,
	}
}

// advance 返回 current 位置的字节,并往后移动一位
func (t *tokenizer) advance() byte {
	b := t.src[t.current]
	t.current++
	return b
}

// peek 读取 current 位置的字节
func (t *tokenizer) peek() byte {
	if t.current >= len(t.src) {
		return 0
	}
	return t.src[t.current]
}

// peeks two chars ahead
// peekNext 返回 current 后一个的字节
func (t *tokenizer) peekNext() byte {
	if t.isAtEnd() {
		return 0
	}
	return t.src[t.current+1]
}

// string 返回截止到下一个 ' 的 Token
func (t *tokenizer) string() (Token, error) {
	// 持续读取到下一个 '
	for t.peek() != '\'' && !t.isAtEnd() {
		t.advance()
	}

	if t.isAtEnd() { // 边界检测, '' 没有闭环
		return Token{}, errors.New("unterminated string")
	}

	t.advance()

	return t.makeToken(TokenString), nil
}

// number 返回截止到下一个非数字的 Token
func (t *tokenizer) number() (Token, error) {
	// SimpleDB just supports integers
	// which means no checks for decimal part are run
	for isDigit(t.peek()) {
		t.advance()
	}

	return t.makeToken(TokenNumber), nil
}

// identifier 返回截止到下一个非字母和数字的 Token
func (t *tokenizer) identifier() (Token, error) {
	t.toNextWhitespace()

	return t.makeToken(t.identifierType()), nil
}

// toNextWhitespace 持续读取到下一个非字母和数字的字节
func (t *tokenizer) toNextWhitespace() {
	for isAlpha(t.peek()) || isDigit(t.peek()) {
		t.advance()
	}
}

// isKeyword 返回相对位置的 [t.start + start:t.start + start + len] 中的内容是否为 keyword
func (t *tokenizer) isKeyword(start int, len int, keyword string) bool {
	return isKeyword(t.src, t.start, t.current, start, len, keyword)
	// return t.current-t.start == start+len && keyword == t.src[t.start+start:t.start+start+len]
}

// isKeyword 返回 src[from+start:from+start+l] 中 的内容是否为 keyword
func isKeyword(src string, from int, to int, start int, l int, keyword string) bool {
	// 检查 start+l 正好在 [from:to] 的区间内,不会出现越界的情况
	size := to-from == start+l
	match := ""
	if size {
		match = src[from+start : from+start+l]
	}

	return size && keyword == match
}

// identifierType 返回从 start 开始检测到的标识符类型
func (t *tokenizer) identifierType() tokenType {
	switch t.src[t.start] { // 所有调用 isKeyword 方法的首个参数都必须为1,这是因为访问字符时没有移动到下一个字符
	case 'a':
		if t.isKeyword(1, 1, "s") { // as
			return TokenAs
		}
		if t.isKeyword(1, 2, "nd") { // and
			return TokenAnd
		}
	case 'b':
		if t.isKeyword(1, 4, "egin") { // begin
			return TokenBegin
		}
	case 'c':
		if t.isKeyword(1, 5, "ommit") { // commit
			return TokenCommit
		}
		if t.isKeyword(1, 5, "reate") { // create
			return TokenCreate
		}
	case 'd':
		if t.isKeyword(1, 5, "elete") { // delete
			return TokenDelete
		}
	case 'f':
		if t.isKeyword(1, 3, "rom") { // from
			return TokenFrom
		}
	case 'i':
		if t.isKeyword(1, 5, "nsert") { // insert
			return TokenInsert
		}
		if t.isKeyword(1, 2, "nt") { // int
			return TokenInt
		}
		if t.isKeyword(1, 3, "nto") { // into
			return TokenInto
		}
		if t.isKeyword(1, 4, "ndex") { // index
			return TokenIndex
		}
	case 'o':
		if t.isKeyword(1, 1, "n") { // on
			return TokenOn
		}
		if t.isKeyword(1, 4, "rder") && t.match(' ') { // order
			t.toNextWhitespace()
			if t.isKeyword(6, 2, "by") { // order by
				return TokenOrderBy
			}
		}
	case 'r':
		if t.isKeyword(1, 7, "ollback") { // rollback
			return TokenRollback
		}
	case 's':
		if t.isKeyword(1, 2, "et") { // set
			return TokenSet
		}
		if t.isKeyword(1, 5, "elect") { // select
			return TokenSelect
		}
	case 't':
		if t.isKeyword(1, 4, "able") { // table
			return TokenTable
		}
		if t.isKeyword(1, 3, "ext") { // text
			return TokenText
		}
	case 'u':
		if t.isKeyword(1, 5, "pdate") { // update
			return TokenUpdate
		}
	case 'w':
		if t.isKeyword(1, 4, "here") { // where
			return TokenWhere
		}
	case 'v':
		if t.isKeyword(1, 3, "iew") { // view
			return TokenView
		}
		if t.isKeyword(1, 5, "alues") { // values
			return TokenValues
		}
		if t.isKeyword(1, 6, "archar") { // varchar
			return TokenVarchar
		}
	}
	return TokenIdentifier
}

// isDigit 返回是否为数字
func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// isAlpha 返回是否为字母[a-zA-Z_]
func isAlpha(b byte) bool {
	return b >= 'a' && b <= 'z' ||
		b >= 'A' && b <= 'Z' || b == '_'
}
