# Round 2 commands

HEAD: 0addcc47dc7836716875485911c7433214c4fe14

## `go build ./...`

exit: 0

```

```

## `go test -count=1 ./...`

exit: 0

```
ok  	github.com/zfdupont/payments-ledger/cmd/ledger	0.729s
ok  	github.com/zfdupont/payments-ledger/internal/api	1.560s
ok  	github.com/zfdupont/payments-ledger/internal/auth	1.545s
?   	github.com/zfdupont/payments-ledger/internal/dbtest	[no test files]
ok  	github.com/zfdupont/payments-ledger/internal/ledger	1.836s
ok  	github.com/zfdupont/payments-ledger/internal/migrate	1.371s
?   	github.com/zfdupont/payments-ledger/migrations	[no test files]
```

## `go vet ./...`

exit: 0

```

```

## `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run`

exit: 0

```
0 issues.
```

