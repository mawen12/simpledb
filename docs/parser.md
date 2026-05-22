# Parser

负责将 SQL 字符串解析为语法树,处理流程为:
```
原始文本
   ↓
Tokenizer / Lexer
   ↓
Token 流
   ↓
Parser
   ↓  
AST / 语法树          
```

## Tokenizer

将文本切块,底层是基于 `byte`,处理的是符号/空格/字母/数字

## Lexer

识别 Token 类型,转换为 `Token`

## Parser

基于语法规则理解 token 之间的关系,每次访问都是 `Token`,且应用 SQL 语法规则

Field -> Identifier
TableName -> Identifier
WHERE Field1 = Value1 AND Field2 = Value2 
    => Expression = Expression => Term 
    => Expression = Expression => Term
                                    => Predicate 

## Command

普通文本经过 Parser 解析后的结果为 Command.