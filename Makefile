.PHONEY: run-server
run-server:
	go run ./cmd/simpledb

.PHONEY: run-client
run-client:
	go run ./cmd/client
