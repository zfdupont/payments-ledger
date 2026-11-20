# Round 1 commands

HEAD: cef57ba498b31268980312848ee0070e6ab56a45
Env: DATABASE_URL and ADMIN_DATABASE_URL set to the compose owner role (DB tests run)

## `go build ./...`
exit: 0
```

```

## `go test -count=1 ./...`
exit: 0
```
ok  	github.com/zfdupont/payments-ledger/cmd/ledger	0.427s
ok  	github.com/zfdupont/payments-ledger/internal/api	1.067s
?   	github.com/zfdupont/payments-ledger/internal/dbtest	[no test files]
ok  	github.com/zfdupont/payments-ledger/internal/ledger	1.257s
ok  	github.com/zfdupont/payments-ledger/internal/migrate	1.059s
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
