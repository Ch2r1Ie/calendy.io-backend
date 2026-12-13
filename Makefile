run:
	set -a && . ./.env.local && set +a && go run .

check:
	gofmt -l .
	go vet ./...
	go build ./...
