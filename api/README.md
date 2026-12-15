# api

В этой директории принято размещать proto-файлы или файлы в формате OpenAPI/Swagger для описания контракта сервиса.

## Генерация gRPC-кода

Контракт `metrics.proto` проверен с `protoc 37.0`, `protoc-gen-go v1.36.12` и `protoc-gen-go-grpc 1.6.2`. После изменения контракта выполните `make generate-proto` из корня репозитория. Эквивалентная прямая команда:

```bash
protoc --proto_path=. \
  --go_out=. --go_opt=module=github.com/EvgeniyAleksandrov/metrics-server \
  --go-grpc_out=. --go-grpc_opt=module=github.com/EvgeniyAleksandrov/metrics-server \
  api/metrics.proto
```

Сгенерированные файлы `internal/proto/metrics.pb.go` и `internal/proto/metrics_grpc.pb.go` хранятся в репозитории, поэтому для обычной сборки генераторы не требуются.