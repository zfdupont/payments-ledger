# Round 2 commands

HEAD: d5a66dd98d0855f14ea52a944527487de7e06acb
Env: DATABASE_URL and ADMIN_DATABASE_URL set to the compose owner role (DB tests run)

## `go build ./...`
exit: 0
```

```

## `go test -count=1 ./...`
exit: 0
```
ok  	github.com/zfdupont/payments-ledger/cmd/ledger	0.395s
ok  	github.com/zfdupont/payments-ledger/internal/api	0.994s
?   	github.com/zfdupont/payments-ledger/internal/dbtest	[no test files]
ok  	github.com/zfdupont/payments-ledger/internal/ledger	1.462s
ok  	github.com/zfdupont/payments-ledger/internal/migrate	0.801s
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

## skip check: `go test -count=1 -v ./... | grep -c -- '--- SKIP'`
```
0
```
