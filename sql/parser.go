package sql

import "github.com/luigitni/simpledb/storage"

// Entire grammar for the SQL subset supported by SimpleDB
// <Field> := TokenIdentifier
// <Constant> := TokenString | TokenNumber
// <Expression> := <Field> | <Constant>
// <Term> := <Expression> = <Expression>
// <Predicate> := <Term> [AND <Predicate>]
// <Query> := SELECT <SelectList> FROM <TableList> [ WHERE <Predicate> ] [ORDER BY <Field> [, <FieldList>]]
// <SelectList> := <Field> [, <SelectList> ]
// <TableList> := TokenIdentifier [, <TableList> ]
// <UpdateCmd> := <Insert> | <Delete> | <Modify> | <Create>
// <Create> := <CreateTable> | <CreateView> | <CreateIndex>
// <Insert> := INSERT INTO TokenIdentifier ( <FieldList> ) VALUES ( <ConstList> )
// <FieldList> := <Field> [, <FieldList> ]
// <ConstList> := <Constant> [, <ConstList> ]
// <Delete> := DELETE FROM TokenIdentifier [ WHERE <Predicate> ]
// <Modify> := UPDATE TokenIdentifier SET <Field> = <Expression> [ WHERE <Predicate> ]
// <CreateTable> := CREATE TABLE TokenIdentifier ( <FieldDefs> )
// <FieldDefs> := <FieldDef> [, <FieldDefs> ]
// <FieldDef> := TokenIdentifier <TypeDef>
// <TypeDef> := INT | TEXT | VARCHAR ( TokenNumber )
// <CreateView> := CREATE VIEW TokenIdentifier AS <Query>
// <CreateIndex> := CREATE INDEX TokenIdentifier ON TokenIdentifier ( <Field> )
// <BegingTransaction> := BEGIN
// <Commit> := COMMIT
// <Rollback> := ROLLBACK

type Parser struct {
	*Lexer
}

func NewParser(src string) Parser {
	return Parser{
		Lexer: NewLexer(newTokenizer(src)),
	}
}

func (p Parser) Parse() (Command, error) {
	if ok, cmd := p.isTCL(); ok { // 是否为 TCL 语言
		return cmd, nil
	}

	// DML#Select
	if p.isQuery() {
		return p.Query()
	}

	// DML#INSERT/UPDATE/DELETE
	if p.isDML() {
		return p.dml()
	}

	// DDL#CREATE/ALERT/DROP/TRUNCATE
	return p.ddl()
}

// field 返回当前字段名,并移动到下一个 token
func (p Parser) field() (string, error) {
	return p.eatIdentifier()
}

// constant 读取常量值
func (p Parser) constant() (storage.Value, error) {
	// 检查值是否为字符串
	if p.matchStringValue() {
		// 返回当前字符串的值,并移动到下一个 token
		s, err := p.eatStringValue()
		if err != nil {
			return storage.Value{}, err
		}
		// remove quotes from the parsed raw string
		// 移除字符串两侧的单引号,并对字符串进行长度前缀编码处理
		return storage.ValueFromGoString(s[1 : len(s)-1]), nil
	}

	// 不是字符串,值就是 Int, SimpleDB 仅支持这两种
	v, err := p.eatIntValue()
	if err != nil {
		return storage.Value{}, err
	}

	// 将数字的值转换为长度前缀编码的长度
	return storage.ValueFromInteger[storage.Int](storage.SizeOfInt, storage.Int(v)), nil
}

// expression 读取并解析下一个表达式,比如 A=B,需要调用两次,首次范围 Expression{fname="A"},下次返回 Expression{val="B"}
func (p Parser) expression() (Expression, error) {
	// 如果是表达式开头,则读取字段
	if p.matchIdentifier() {
		// 读取字段名,并移动到下一个
		f, err := p.field()
		if err != nil {
			return Expression{}, err
		}
		// 使用字段构建 Expression
		return NewExpressionWithField(f), nil
	}

	// 否则读取值,值可能是 string/integer
	c, err := p.constant()
	if err != nil {
		return Expression{}, err
	}
	return NewExpressionWithVal(c), nil
}

// term
func (p Parser) term() (Term, error) {
	// 解析表达式的左侧
	lhs, err := p.expression()
	if err != nil {
		return Term{}, err
	}

	// 读取 = 
	if err := p.eatTokenType(TokenEqual); err != nil {
		return Term{}, err
	}

	// 解析表达式的右侧
	rhs, err := p.expression()
	if err != nil {
		return Term{}, err
	}
	// 创建 term
	return newTerm(lhs, rhs), nil
}

// predicate 解析 where 后面的部分,此处仅支持 AND
func (p Parser) predicate() (Predicate, error) {
	// 读取第一个条件,比如 A = B
	term, err := p.term()
	if err != nil {
		return Predicate{}, err
	}

	// 构建 Predicate
	pred := newPredicateWithTerm(term)
	// check if the next token is an AND
	// if not, we are done, otherwise recursively add another predicate

	// 如果不是 AND,则退出
	if !p.matchTokenType(TokenAnd) {
		return pred, nil
	}

	// 读取 AND
	if err := p.eatTokenType(TokenAnd); err != nil {
		return Predicate{}, err
	}

	// 递归读取条件
	other, err := p.predicate()
	if err != nil {
		return Predicate{}, nil
	}

	// 合并 Term
	pred.CojoinWith(other)
	return pred, nil
}

// Query parsing methods
// <Query> := SELECT <SelectList> FROM <TableList> [ WHERE <Predicate> ] [ ORDER BY <Field>,]
func (p Parser) Query() (Query, error) {
	// 检查当前 token = SELECT,然后位移到下一个 Token
	if err := p.eatTokenType(TokenSelect); err != nil {
		return Query{}, err
	}

	// 读取字段名
	selects, err := p.selectList()
	if err != nil {
		return Query{}, err
	}

	// 检查当前 token = FROM,然后位移到下一个 Token
	if err := p.eatTokenType(TokenFrom); err != nil {
		return Query{}, err
	}

	// 读取表名
	tables, err := p.tableList()
	if err != nil {
		return Query{}, err
	}

	q := NewQuery(selects, tables)

	// 检查 where
	if p.matchTokenType(TokenWhere) {
		// 检查当前 token = WHERE,然后位移到下一个 Token
		if err := p.eatTokenType(TokenWhere); err != nil {
			return Query{}, err
		}

		// 读取条件
		pred, err := p.predicate()
		if err != nil {
			return Query{}, err
		}

		q.predicate = pred
	}

	// 检查 ORDER BY
	if p.matchTokenType(TokenOrderBy) {
		// 解析 ORDER BY
		orderByFields, err := p.orderBy()
		if err != nil {
			return Query{}, err
		}

		q.orderByFields = orderByFields
	}

	return q, nil
}

// orderBy 解析读取 order by 之后的部分
func (p Parser) orderBy() ([]string, error) {
	// 读取 ORDER BY
	p.eatTokenType(TokenOrderBy)

	// 读取字段
	ff, err := p.fieldList()
	if err != nil {
		return nil, err
	}

	return ff, nil
}

// selectList 递归读取该字段列表,按 [field ,] 来读取,当之后没有逗号时,便结束,返回字段列表
func (p Parser) selectList() ([]string, error) {
	var sl []string
	f, err := p.field()
	if err != nil {
		return nil, err
	}

	sl = append(sl, f)
	// 没有遇到 , 时,代表之后没有字段了,即返回
	if !p.matchTokenType(TokenComma) {
		return sl, nil
	}

	// 读取 , 并移动到下一个 token
	p.eatTokenType(TokenComma)

	// 递归调用
	other, err := p.selectList()
	if err != nil {
		return nil, err
	}

	sl = append(sl, other...)
	return sl, nil
}

// tableList 递归读取该字段列表,按 [table ,] 来读取,当之后没有逗号时,便结束,返回字段列表
// 该方法本质上与 selectList 逻辑一致,只是为了区分场景
func (p Parser) tableList() ([]string, error) {
	var tl []string
	f, err := p.eatIdentifier()
	if err != nil {
		return nil, err
	}

	tl = append(tl, f)
	if !p.matchTokenType(TokenComma) {
		return tl, nil
	}

	if err := p.eatTokenType(TokenComma); err != nil {
		return nil, err
	}

	other, err := p.tableList()
	if err != nil {
		return nil, err
	}

	tl = append(tl, other...)
	return tl, nil
}
