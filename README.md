# MOTSELL Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/motsell/partner-go-sdk.svg)](https://pkg.go.dev/github.com/motsell/partner-go-sdk)

[Русский](#русский) · [Go package docs](https://pkg.go.dev/github.com/motsell/partner-go-sdk) · [API reference](https://api.motsell.com/api/external/v1/docs)

Read your MOTSELL account's balance, VPS plans, order status and server inventory from Go. Use the client in a billing report or a deployment dashboard that needs to know when an order is fulfilled.

## Getting started

You need an account with ordinary MOTSELL reseller API access. Sign in to the [API settings](https://motsell.com/en/portal/api) and create a read-only key. If the API tab is missing, ask support about access; buying a VPS alone does not guarantee API eligibility. See the [VPS catalogue](https://motsell.com/en/vps-vds) if you are choosing a server.

Install with Go 1.23 or newer:

```sh
go get github.com/motsell/partner-go-sdk
```

Supply your own key in `MOTSELL_API_KEY` through your environment or secret manager. Keep it out of source control. The following program reads active VPS prices in integer USD cents; it does not place an order.

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"

    motsell "github.com/motsell/partner-go-sdk"
)

func main() {
    client, err := motsell.New(os.Getenv("MOTSELL_API_KEY"))
    if err != nil {
        log.Fatal(err)
    }
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    catalog, err := client.Catalog(ctx, "en")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("Catalog revision:", catalog.Revision)
    for _, plan := range catalog.Items {
        if plan.ResourceKind == "server" && plan.Active {
            fmt.Printf("%s / %s: %d USD cents\n", plan.ProductCode, plan.TermCode, plan.UnitCents)
        }
    }
}
```

The catalogue is specific to the API account. For an existing purchase, use `Order(ctx, id)` to read its status. `Servers(ctx)` and `Server(ctx, id)` return a narrow inventory view without IP addresses or passwords.

## Supported methods

| Go method | API endpoint | Required scope |
|---|---|---|
| `Account(ctx)` | `GET /account` | `account:read` |
| `Catalog(ctx, "en")` | `GET /catalog?locale=en` | `catalog:read` |
| `Locations(ctx)` | `GET /catalog/locations` | `catalog:read` |
| `Templates(ctx)` | `GET /catalog/templates` | `catalog:read` |
| `Orders(ctx, 50)` | `GET /orders?limit=50` | `orders:read` |
| `Order(ctx, id)` | `GET /orders/{id}` | `orders:read` |
| `Servers(ctx)` | `GET /servers` | `resources:read` |
| `Server(ctx, id)` | `GET /servers/{id}` | `resources:read` |

`Catalog` accepts `en` or `ru`; an empty locale defaults to English. `Orders` takes a limit from 1 to 200. The SDK returns selected response fields rather than the complete API objects. The location list does not guarantee capacity. White-label operations, order creation, renewals and VPS changes are outside the SDK's scope. Ordering through the full API requires the appropriate permissions and balance.

## Requests and errors

The client uses the Go standard library, with a fixed HTTPS endpoint on `api.motsell.com`. It does not follow redirects, use environment-configured HTTP proxies, print requests or send telemetry. Each request has a 15-second maximum client timeout and a 4 MiB response limit; your context may impose a shorter deadline.

Use `errors.As` with `*motsell.HTTPStatusError` to inspect the HTTP status code. Error messages omit server response text and credentials. Cancellation and deadlines can be checked with `errors.Is`. Use only keys and accounts that you are authorized to access.

Contract: [MOTSELL API 1.0.0, OpenAPI 3.1.0](https://api.motsell.com/api/external/v1/openapi.json). The SDK's tests use synthetic responses and a local mock transport. No credentials or paid VPS are needed to run `go test ./...`.

## License

[MIT](LICENSE)

## Русский

Клиент для чтения баланса MOTSELL, тарифов, состояния заказов и списка VPS из Go. Подходит для отчёта по расходам или панели, в которой нужно проверить, выдан ли сервер.

Для работы нужен аккаунт с обычным партнёрским API-доступом. Откройте [раздел API в кабинете](https://motsell.com/ru/portal/api) и создайте ключ только для чтения. Если раздела нет, уточните условия доступа у поддержки: сама покупка VPS не гарантирует подключение API. Выбрать сервер можно в [каталоге VPS](https://motsell.com/ru/vps-vds).

Установите пакет командой `go get github.com/motsell/partner-go-sdk` (Go 1.23 или новее). Передайте свой ключ через переменную окружения `MOTSELL_API_KEY`, не добавляйте его в код и репозиторий. Пример выше выводит цены; замените `"en"` на `"ru"`, если нужны русские названия тарифов. Суммы приходят в целых центах USD, а каталог привязан к API-аккаунту.

Для просмотра баланса используйте `Account(ctx)`, для списка заказов `Orders(ctx, 50)`, для состояния отдельного заказа `Order(ctx, id)`. Методы `Servers` и `Server` возвращают основные сведения о VPS без IP-адресов и паролей. Остальные доступные методы и необходимые права ключа перечислены в таблице.

Клиент не создаёт и не продлевает заказы, не изменяет VPS. В полном API для таких операций нужны отдельные права и средства на балансе. Список локаций не подтверждает наличие серверной мощности.

Все запросы идут по HTTPS на `api.motsell.com`, без перенаправлений и прокси из переменных окружения. Лимит времени запроса 15 секунд, лимит ответа 4 МиБ. Более короткий тайм-аут можно задать через `context.WithTimeout`. `HTTPStatusError` сообщает HTTP-код без содержимого ответа или ключа. Библиотека не пишет логи и не собирает телеметрию.

Тесты `go test ./...` работают локально с синтетическими данными. Для них не нужны API-ключ или сервер. Документация пакета Go размещена на [pkg.go.dev](https://pkg.go.dev/github.com/motsell/partner-go-sdk), а полная спецификация доступна в [документации API](https://api.motsell.com/api/external/v1/docs).
