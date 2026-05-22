package sql

import (
	"errors"
	"io"
)

var ErrInvalidSyntax = errors.New("invalid syntax")

// 词法分析器,底层使用分词器读取 Token
type Lexer struct {
	tokenizer *tokenizer
	current   Token
}

func NewLexer(tokenizer *tokenizer) *Lexer {
	lx := &Lexer{
		tokenizer: tokenizer,
	}
	lx.nextToken()
	return lx
}

func (lexer *Lexer) matchTokenType(t tokenType) bool {
	return lexer.current.TokenType == t
}

func (lexer *Lexer) matchIntValue() bool {
	return lexer.matchTokenType(TokenNumber)
}

func (lexer *Lexer) matchStringValue() bool {
	return lexer.matchTokenType(TokenString)
}

// matchKeyword 返回当前 Token 是否为 Keyword,且为指定内容
func (lexer *Lexer) matchKeyword(keyword string) bool {
	return lexer.current.TokenType > keywordTokens &&
		tokenToString(lexer.tokenizer.src, lexer.current) == keyword
}

func (lexer *Lexer) matchIdentifier() bool {
	return lexer.current.TokenType == TokenIdentifier
}

// eatTokenType 检查当前 token 是否为目标值,如果是的话,就位移到下一个 token
func (lexer *Lexer) eatTokenType(t tokenType) error {
	if !lexer.matchTokenType(t) {
		return ErrInvalidSyntax
	}
	return lexer.nextToken()
}

// eatIntValue 返回当前 token 值,并移动到下一个 token
func (lexer *Lexer) eatIntValue() (int, error) {
	if !lexer.matchIntValue() {
		return 0, ErrInvalidSyntax
	}

	defer lexer.nextToken()
	return tokenToIntVal(lexer.tokenizer.src, lexer.current)
}

// eatStringValue 返回当期 token 值,并移动到下一个 token
func (lexer *Lexer) eatStringValue() (string, error) {
	// 语法检查
	if !lexer.matchStringValue() {
		return "", ErrInvalidSyntax
	}
	// 最后移动到下一个 token
	defer lexer.nextToken()

	// 读取字符串的内容
	return tokenToString(lexer.tokenizer.src, lexer.current), nil
}

func (lexer *Lexer) eatKeyword(kw string) error {
	if !lexer.matchKeyword(kw) {
		return ErrInvalidSyntax
	}
	lexer.nextToken()
	return nil
}

// eatIdentifier 返回当前 token 值,并移动到下一个 token
func (lexer *Lexer) eatIdentifier() (string, error) {
	// 此处必须为 identifier
	if !lexer.matchIdentifier() {
		return "", ErrInvalidSyntax
	}

	// 最后移动到下一个 token
	defer lexer.nextToken()

	// 读取当前 token 的内容
	return tokenToString(lexer.tokenizer.src, lexer.current), nil
}

// nextToken 通过分词器读取下一个 Token,并保存
func (lexer *Lexer) nextToken() error {
	tkn, err := lexer.tokenizer.nextToken()
	if err != nil && err != io.EOF {
		return ErrInvalidSyntax
	}
	lexer.current = tkn
	return nil
}
