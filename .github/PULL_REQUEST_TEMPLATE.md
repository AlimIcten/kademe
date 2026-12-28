## Summary

- Brief description of the change.

## Checklist

- [ ] `go vet ./internal/...` passes
- [ ] `go test -race ./internal/...` passes
- [ ] `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...` passes
- [ ] `cd frontend && npm run build` passes
- [ ] No binaries, archives, or secrets committed
