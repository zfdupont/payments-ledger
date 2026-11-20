# Round 1 commands

HEAD: a2d90e41600b7d4f473895700952755b2a1ab79f

## `go build ./...`

exit: 0

```

```

## `go test -count=1 ./...`

exit: 0

```
ok  	github.com/zfdupont/payments-ledger/cmd/ledger	1.421s
ok  	github.com/zfdupont/payments-ledger/internal/api	1.690s
ok  	github.com/zfdupont/payments-ledger/internal/auth	1.823s
?   	github.com/zfdupont/payments-ledger/internal/dbtest	[no test files]
ok  	github.com/zfdupont/payments-ledger/internal/ledger	1.528s
ok  	github.com/zfdupont/payments-ledger/internal/migrate	1.518s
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

