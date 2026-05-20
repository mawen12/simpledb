package sql

type BeginTransactionCommand struct{}

func (cmd BeginTransactionCommand) Type() CommandType {
	return CommandTypeTCLBegin
}

type CommitTransactionCommand struct{}

func (cmd CommitTransactionCommand) Type() CommandType {
	return CommandTypeTCLCommit
}

type RollbackTransactionCommand struct{}

func (cmd RollbackTransactionCommand) Type() CommandType {
	return CommandTypeTCLRollback
}

// isTCL 是否为 Transaction Control Language （事务控制语言）
func (p Parser) isTCL() (bool, Command) {
	if p.matchKeyword("begin") { // 事务开始
		return true, BeginTransactionCommand{}
	}

	if p.matchKeyword("commit") { // 事务提交
		return true, CommitTransactionCommand{}
	}

	if p.matchKeyword("rollback") { // 事务回滚
		return true, RollbackTransactionCommand{}
	}

	return false, nil
}
