# maxclientapi-go

Fork [liyaFPV/maxclientapi-go](https://github.com/liyaFPV/maxclientapi-go),
основанная на [arsrus721/maxclientapi-go](https://github.com/arsrus721/maxclientapi-go).
Добавлены вход по QR-ссылке, хранение сессий, бинарный транспорт и примеры.
Лицензия MIT, исходное уведомление об авторских правах сохранено в [LICENSE](LICENSE).

Go-библиотека для работы с пользовательским WebSocket API мессенджера MAX.
Это **не официальный Bot API**: автоматизация работает от имени вашего аккаунта.

**[Мини-документация всех публичных функций: параметры и результаты](API.md)**

## Установка из своего fork

После публикации fork:

```sh
go get github.com/liyaFPV/maxclientapi-go@latest
```

```go
import maxclientapi "github.com/liyaFPV/maxclientapi-go"
```

Путь Go-модуля регистрозависим: используйте именно `liyaFPV`, как в `go.mod`.
Инструкция по публикации: [FORK.md](FORK.md).

## Вход без поиска токенов

Установите Go (1.18+). Браузер и графическая среда на сервере не нужны.
Запустите из каталога репозитория:

```sh
go run ./cmd/max-login
```

Команда выдаст секретную ссылку на страницу с QR-кодом. Откройте её в браузере
и отсканируйте QR сканером приложения MAX. После подтверждения сессия
сохранится в `max-session.json`. Токен получает только Go-программа, не страница.
QR имеет ограниченный срок действия; после истечения запустите вход заново.
Аккаунты с дополнительным паролем 2FA пока не поддерживаются этим способом.

Дополнительные параметры:

```sh
go run ./cmd/max-login -session max-session.work.json -timeout 10m
# Повторный вход с заменой существующей сессии:
go run ./cmd/max-login -force
```

Для удалённого сервера используйте HTTPS reverse proxy:

```sh
go run ./cmd/max-login -listen 127.0.0.1:8080 -public-url https://login.example.com
```

Либо пробросьте порт через SSH (`ssh -L 8080:127.0.0.1:8080 user@server`)
и запускайте с `-listen 127.0.0.1:8080`. Ссылка localhost будет открываться
на вашем компьютере через туннель. Для прямого доступа можно указать
`-listen 0.0.0.0:8080 -public-url https://login.example.com`, но TLS должен
обеспечивать reverse proxy. Не публикуйте вход по незашифрованному HTTP.
Библиотека не настраивает DNS, firewall, TLS и туннели автоматически.

**Файл сессии даёт доступ к аккаунту.** Не отправляйте его другим людям,
не публикуйте в Git и не записывайте его содержимое в логи. Файл создаётся
с правами `0600`; стандартное имя добавлено в `.gitignore`. Если выбрали другое
имя, добавьте его в `.gitignore` самостоятельно. Ссылка входа также секретная:
передавайте её только владельцу аккаунта, не сохраняйте в публичные логи.

## Использование для пользовательского бота

```go
package main

import (
    "log"

    maxclientapi "github.com/liyaFPV/maxclientapi-go"
)

func main() {
    client, err := maxclientapi.NewChatClientFromSession("max-session.json")
    if err != nil {
        log.Fatal(err) // Сначала выполните max-login.
    }
    if err := client.Connect(); err != nil {
        log.Fatal(err)
    }
    defer client.Stop()
    client.StartKeepalive(0)

    for {
        message := client.GetMessageBlocking()
        if message["type"] == "text" && message["text"] == "/ping" {
            client.SendMessage(message["chat_id"], "pong")
        }
    }
}
```

`LoadSession` проверяет формат файла, но не валидность токена на сервере.
Если сессия отозвана или истекла, выполните вход заново с `-force`.
Текущий `Connect` устанавливает соединение, но не ждёт подтверждения авторизации.
Неофициальный протокол MAX может меняться; QR-вход и обмен сообщениями
используют реализацию протокола этой библиотеки.

## Вход из своего приложения

```go
login, err := maxclientapi.LoginMax(ctx, maxclientapi.LoginOptions{
    ListenAddress: "127.0.0.1:8080",
    // PublicURL: "https://login.example.com", // Для удалённого сервера.
})
if err != nil {
    return err
}
defer login.Close()
fmt.Println("Откройте:", login.URL) // Можно отправить владельцу аккаунта.
session, err := login.Wait(ctx)
if err != nil {
    return err
}
// Результат: session.Token и session.DeviceID.
if err := session.Save("max-session.json"); err != nil {
    return err
}
client := session.NewChatClient(maxclientapi.WithDebug(false))
_ = client
```

`LoginMax` возвращает ссылку сразу; `Wait` ждёт подтверждения, ошибки или
отмены контекста. `Close` закрывает страницу и соединение входа.
Альтернативный `LoginWithBrowser` оставлен для локального входа через Chrome.

Старый способ `NewChatClient(token, deviceID, options...)` также поддерживается.
Простой пример с подробными комментариями, QR-входом и обработкой сообщений:
[example_code/example.go](example_code/example.go).

```sh
go run ./example_code
```

Пример намеренно без флагов и автоматических переключений: при каждом запуске
вызывает `LoginMax`, выдаёт ссылку, ждёт подтверждения QR и сохраняет сессию.
В комментариях показано, как заменить вход загрузкой сохранённой сессии,
настроить адрес для сервера и отправить сообщение. Команда `/ping` получает
ответ `pong`. Для остановки нажмите Ctrl+C. Отдельно запускать `max-login` не нужно.

Обработка всех доступных типов событий, отправка файлов и таблица копируемых
блоков описаны в [example_code/README.md](example_code/README.md).
Не все типы сообщений MAX уже поддерживаются библиотекой — ограничения
перечислены там же, без несуществующих методов в примере.

## Проверки

```sh
go test ./...
go vet ./...
```

Тесты не выполняют реальный вход и не требуют аккаунта MAX.

Транспорт актуального веб-клиента: `wss://api.oneme.ru/websocket`, бинарные
WebSocket-пакеты с заголовком версии 10, MessagePack и LZ4. Старый адрес
`ws-api.oneme.ru` и отправка JSON больше не используются по умолчанию.
