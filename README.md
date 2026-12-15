# maxclientapi-go

Неофициальная Go-библиотека для работы с MAX от имени пользовательского аккаунта.
Подходит для пользовательских ботов и небольших интеграций: читать сообщения,
отвечать в чаты, обрабатывать вложения и отправлять файлы.

Для входа не нужно искать токены в браузере. Программа выдаёт ссылку на страницу
с QR-кодом, вы подтверждаете вход в приложении MAX — и получаете токен и deviceId
прямо в Go-коде. Работает на ПК и на сервере без установленного браузера.

Это пользовательский API, **не официальный Bot API**. Все действия выполняются
от вашего аккаунта.

## Установка

В каталоге своего Go-проекта:

```sh
go get github.com/liyaFPV/maxclientapi-go@latest
```

Импорт:

```go
import maxclientapi "github.com/liyaFPV/maxclientapi-go"
```

## Быстрый старт

Простой бот, который входит по QR и отвечает `pong` на `/ping`:

```go
package main

import (
	"context"
	"fmt"
	"log"

	maxclientapi "github.com/liyaFPV/maxclientapi-go"
)

func main() {
	ctx := context.Background()

	login, err := maxclientapi.LoginMax(ctx, maxclientapi.LoginOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer login.Close()

	fmt.Println("Откройте ссылку и подтвердите вход в MAX:", login.URL)

	session, err := login.Wait(ctx)
	if err != nil {
		log.Fatal(err)
	}
	login.Close()

	// Данные входа: session.Token и session.DeviceID.
	client := session.NewChatClient()
	if err := client.Connect(); err != nil {
		log.Fatal(err)
	}
	client.StartKeepalive(0)

	for {
		message := client.GetMessageBlocking()
		if message["type"] == "text" && message["text"] == "/ping" {
			if chatID := message["chat_id"]; chatID != nil {
				client.SendMessage(chatID, "pong")
			}
		}
	}
}
```

Откройте выданную ссылку, отсканируйте QR сканером в приложении MAX и подтвердите
вход. `LoginMax` возвращает ссылку сразу, а `Wait` ждёт результата. По умолчанию
на вход даётся пять минут; если QR истёк, запустите вход заново.

## Вход на сервере

На своём компьютере можно оставить `LoginOptions{}`: страница будет доступна
на `127.0.0.1` со свободным портом. Для удалённого сервера нужно сделать эту
страницу доступной в вашем браузере.

Если есть домен и HTTPS reverse proxy:

```go
login, err := maxclientapi.LoginMax(ctx, maxclientapi.LoginOptions{
	ListenAddress: "127.0.0.1:8080",
	PublicURL:     "https://login.example.com",
})
```

Направьте запросы с `login.example.com` на `127.0.0.1:8080` сервера. Библиотека
сама не выпускает сертификаты и не настраивает домен.

Без домена можно использовать SSH-туннель:

```sh
ssh -L 8080:127.0.0.1:8080 user@server
```

В программе укажите `ListenAddress: "127.0.0.1:8080"` без `PublicURL`.
Выданную localhost-ссылку открывайте на своём компьютере.

## Повторный запуск без QR

Если не хотите подтверждать вход каждый раз, запишите сессию в файл:

```go
if err := session.Save("max-session.json"); err != nil {
	log.Fatal(err)
}
```

При следующем запуске вместо блока входа:

```go
client, err := maxclientapi.NewChatClientFromSession("max-session.json")
if err != nil {
	log.Fatal(err)
}
if err := client.Connect(); err != nil {
	log.Fatal(err)
}
client.StartKeepalive(0)
```

Для отдельного входа есть команда. Запускайте из каталога репозитория:

```sh
go run ./cmd/max-login
```

Она выдаст ссылку и запишет результат в `max-session.json`. Повторный вход:

```sh
go run ./cmd/max-login -force
```

## Сообщения и файлы

```go
// Отправить текст или ссылку.
client.SendMessage(chatID, "Привет!")
client.SendMessage(chatID, "https://example.com")

// Подписаться на конкретный чат.
client.SubscribeChat(chatID)

// Забрать событие без ожидания.
message, ok := client.GetMessage()

// Или дождаться следующего события.
message = client.GetMessageBlocking()
```

Входящие события различаются по полю `type`: `text`, `link`, `photo`,
`photo_with_text`, `video`, `video_with_text`, `file`. Ответы на запросы загрузки
и скачивания приходят в ту же очередь как `url_upload` и `download_link`.

Отправка локального файла проходит в три этапа: запросить адрес через
`RequestURLToSendFile(1)`, загрузить файл по HTTP и передать полученный `fileId`
в `SendFile`. Полный код есть в примере — вместе с обработчиками сообщений,
фото, видео и файлов:

- **[example_code/example.go](example_code/example.go)** — код с подробными комментариями, из которого можно копировать нужные блоки;
- **[example_code/README.md](example_code/README.md)** — пояснения к примеру;
- **[API.md](API.md)** — все публичные функции, параметры и возвращаемые значения.

Запуск примера из каталога репозитория:

```sh
go run ./example_code
```

## Что стоит учитывать

- Фото и видео пока можно отправлять как обычные файлы. Отдельных методов
  отправки медиа, голосовых, стикеров, реакций, редактирования и удаления нет.
- QR-вход с дополнительным паролем 2FA пока не поддерживается.
- `Connect` открывает соединение, но не ждёт подтверждения авторизации.
  Если сессию отозвали, нужно войти заново.
- Методы отправки пока не возвращают подтверждение доставки. Переподключение
  и остановка клиента также имеют ограничения — они описаны в [API.md](API.md).
- MAX может менять неофициальный протокол. Если что-то перестало работать,
  приложите к issue текст ошибки, но не токены и не файл сессии.

**Ссылка входа и файл сессии — секретные.** Не публикуйте их и не добавляйте
в репозиторий. Подтверждайте QR только для программы, которой доверяете:
она получит доступ к вашему аккаунту. Не включайте подробные логи там,
где их содержимое доступно посторонним.

## Разработка

```sh
go test -race ./...
go vet ./...
go build ./...
```

Тесты не требуют аккаунта MAX.

## Лицензия

MIT. Проект основан на [arsrus721/maxclientapi-go](https://github.com/arsrus721/maxclientapi-go).
