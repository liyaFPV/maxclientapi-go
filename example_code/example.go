package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"

	maxclientapi "github.com/liyaFPV/maxclientapi-go"
)

func main() {
	// 1. Создаём страницу входа. Chrome на сервере устанавливать не нужно.
	// context.Background() — обычный контекст без ручной отмены.
	// Timeout можно не указывать: по умолчанию на вход даётся 5 минут.
	ctx := context.Background()
	login, err := maxclientapi.LoginMax(ctx, maxclientapi.LoginOptions{
		ListenAddress: "127.0.0.1:8080",

		// Если запускаете на своём ПК, PublicURL указывать не нужно.
		// Если на сервере — укажите доступный адрес HTTPS reverse proxy,
		// который направляет запросы на 127.0.0.1:8080 этого сервера.
		// PublicURL: "https://login.example.com",
	})
	if err != nil {
		log.Fatal("Не удалось создать страницу входа: ", err)
	}
	defer login.Close()

	// 2. Получаем ссылку. Её можно открыть самому или передать владельцу
	// аккаунта. На странице будет QR: отсканируйте его в приложении MAX
	// и подтвердите вход. Не публикуйте ссылку — она секретная.
	fmt.Println("Откройте ссылку для входа:", login.URL)

	// 3. Ждём подтверждения. Программа остановится на этой строке,
	// пока пользователь не войдёт, не истечёт время или не возникнет ошибка.
	// Токен вернётся в Go-код, а не отобразится посетителю страницы.
	session, err := login.Wait(ctx)
	if err != nil {
		log.Fatal("Не удалось войти в MAX: ", err)
	}

	// 4. Вот результат нашей функции входа: токен и идентификатор устройства.
	// Их не нужно искать вручную. Не печатайте токен и не отправляйте его в чат.
	token := session.Token
	deviceID := session.DeviceID

	// Страница больше не нужна — закрываем её. Повторный Close безопасен.
	login.Close()

	// Необязательно: сохраняем данные, чтобы следующий раз не входить по QR.
	// Файл секретный: он даёт доступ к аккаунту. Не добавляйте его в Git.
	if err := session.Save("max-session.json"); err != nil {
		log.Fatal("Не удалось сохранить сессию: ", err)
	}

	// Для запуска с уже сохранённой сессией вместо шагов 1–4 достаточно:
	// session, err := maxclientapi.LoadSession("max-session.json")
	// if err != nil { log.Fatal(err) }
	// token := session.Token
	// deviceID := session.DeviceID

	// 5. Создаём обычный клиент, как в исходном примере.
	client := maxclientapi.NewChatClient(
		token,
		deviceID,
		maxclientapi.WithDebug(false),
	)
	if err := client.Connect(); err != nil {
		log.Fatal("Не удалось подключиться к MAX: ", err)
	}

	// Поддерживаем соединение: 0 означает стандартный интервал 25 секунд.
	client.StartKeepalive(0)
	fmt.Println("Соединение установлено. Ожидаем сообщения. Для выхода нажмите Ctrl+C.")

	// Connect пока не ждёт подтверждения авторизации сервером.
	// Если сохранённая сессия отозвана, потребуется войти заново.

	// Необязательно: отправить сообщение в конкретный чат или подписаться на него.
	// Замените 123456 на реальный ID чата, затем раскомментируйте строки.
	// chatID := 123456
	// client.SubscribeChat(chatID)
	// client.SendMessage(chatID, "Привет из Go!")

	// ОТПРАВКА ТЕКСТА И ССЫЛКИ: скопируйте нужные строки в свой обработчик.
	// client.SendMessage(chatID, "Обычный текст")
	// client.SendMessage(chatID, "Ссылка: https://example.com")
	// Отдельного метода предпросмотра ссылки нет: оформление зависит от MAX.

	// ОТПРАВКА ЛОКАЛЬНОГО ФАЙЛА состоит из двух шагов:
	// 1) запросить адрес загрузки; 2) обработать событие url_upload ниже.
	// Пример специально допускает только одну ожидающую загрузку.
	var uploadChatID interface{}
	var uploadPath string
	// Чтобы отправить файл при запуске, задайте реальный ID и путь:
	// uploadChatID = int64(123456)
	// uploadPath = "./document.pdf"
	// client.RequestURLToSendFile(1)

	// Фото/видео можно отправить этим способом КАК ФАЙЛ, не как медиасообщение.
	// Методов SendPhoto/SendVideo/SendVoice/SendSticker в библиотеке пока нет.
	// Не выдумывайте поля вложений: для них нужен отдельный протокол загрузки.

	// 6. Получение и обработка ВСЕХ типов событий, которые выдаёт библиотека.
	for {
		// Блокируется до следующего сообщения — постоянно опрашивать клиент не нужно.
		message := client.GetMessageBlocking()
		messageType, _ := message["type"].(string)
		chatID := message["chat_id"]
		if chatID == nil {
			chatID = message["chatId"] // У файлов в текущем API другое имя поля.
		}
		text, _ := message["text"].(string)

		switch messageType {
		case "text":
			// ТЕКСТ: отправитель, чат, текст, ID и время сообщения.
			fmt.Printf("Текст: чат=%v отправитель=%v id=%v время=%v текст=%s\n",
				chatID, message["sender"], message["id"], message["time"], text)

			// Простейшие команды. Вставляйте свою логику сюда.
			// Не отвечайте на каждое сообщение своим же текстом: можно зациклиться.
			if chatID == nil {
				continue
			}
			switch text {
			case "/ping":
				client.SendMessage(chatID, "pong")
			case "/help":
				client.SendMessage(chatID, "Команды: /ping, /link, /help")
			case "/link":
				client.SendMessage(chatID, "https://example.com")
			}

		case "link":
			// ССЫЛКА/SHARE. Текущий парсер также относит сюда текст с elements.
			fmt.Printf("Ссылка/форматированный текст: чат=%v отправитель=%v текст=%s\n",
				chatID, message["sender"], text)
			// Ответить: client.SendMessage(chatID, "Получил ссылку")

		case "photo", "photo_with_text":
			// ФОТО, в том числе с подписью. text пустой, если подписи нет.
			fmt.Printf("Фото: чат=%v отправитель=%v id=%v подпись=%s\n",
				chatID, message["sender"], message["id"], text)
			fmt.Printf("photoId=%v размер=%vx%v baseUrl=%v\n",
				message["photoId"], message["width"], message["height"], message["baseUrl"])
			// Также доступны previewData, photoToken и raw (исходное вложение).
			// baseUrl — НЕ обязательно готовая ссылка на оригинал. Универсальный
			// метод скачивания фото пока не реализован; не склеивайте URL наугад.
			// Не выводите photoToken/raw в публичные логи.

		case "video", "video_with_text":
			// ВИДЕО. Длительность и её единицы задаются протоколом MAX.
			fmt.Printf("Видео: чат=%v отправитель=%v id=%v подпись=%s\n",
				chatID, message["sender"], message["id"], text)
			fmt.Printf("videoId=%v длительность=%v размер=%vx%v\n",
				message["videoId"], message["duration"], message["width"], message["height"])
			// Также доступны thumbnail, token и raw. Токен не публикуйте.
			// Чтобы запросить адрес скачивания, раскомментируйте:
			// client.GetVideoURL(message["videoId"], chatID, message["id"])
			// Результат придёт отдельно в case "download_link" ниже.

		case "file":
			// ФАЙЛ. Имя прислано другим пользователем — не используйте его
			// как путь на диске без проверки (в нём могут быть ../ и разделители).
			fmt.Printf("Файл: чат=%v отправитель=%v id=%v имя=%v размер=%v fileId=%v\n",
				chatID, message["sender"], message["id"], message["name"], message["size"], message["fileId"])
			// Также доступен token. Метода получения URL обычного файла пока нет.
			// Отправить уже загруженный fileId, если MAX разрешает его использование:
			// client.SendFile(targetChatID, message["fileId"])

		case "download_link":
			// Ответ на GetVideoURL, а НЕ новое сообщение в чате.
			// raw содержит ответ сервера с вариантами качества и адресами.
			// Поле video_url в старом парсере ненадёжно (выбор элемента map),
			// поэтому используйте EXTERNAL, только если это непустая строка.
			videoURL, ok := message["EXTERNAL"].(string)
			if !ok || videoURL == "" {
				log.Println("Нет прямой EXTERNAL-ссылки; нужно разобрать варианты из raw")
				continue
			}
			_ = videoURL // Это адрес для HTTP GET. Не публикуйте подписанные URL.
			// Скачивание запускайте только по своей команде и с лимитом размера,
			// а не автоматически для каждого чужого видео.

		case "url_upload":
			// Ответ на RequestURLToSendFile(1), а НЕ входящий файл.
			// Сначала загружаем байты по HTTP, затем отправляем fileId в чат.
			if uploadChatID == nil || uploadPath == "" {
				continue // В этом примере загрузка не запрошена.
			}
			uploadURL, _ := message["url"].(string)
			uploadToken, _ := message["token"].(string)
			fileID := message["fileId"]
			if uploadURL == "" || uploadToken == "" || fileID == nil {
				log.Println("MAX вернул неполные параметры загрузки")
				continue
			}
			if err := uploadFile(uploadURL, uploadPath, uploadToken); err != nil {
				log.Println("Не удалось загрузить файл; проверьте путь и доступность сервера")
				uploadPath = ""
				continue
			}
			client.SendFile(uploadChatID, fileID)
			// SendFile только отправляет запрос: это не подтверждение доставки.
			uploadChatID = nil
			uploadPath = ""
			fmt.Println("Запрос на отправку загруженного файла отправлен")

		default:
			fmt.Printf("Неизвестный тип события: %s\n", messageType)
		}
	}
}

// uploadFile — отдельный копируемый блок для отправки локального файла
// на адрес из события url_upload. Сначала RequestURLToSendFile(1), потом
// эта функция, и только после её успеха — client.SendFile(chatID, fileID).
// Это схема multipart из исходного примера; на реальном аккаунте не проверена.
// Для простоты файл собирается в памяти: пример предназначен для небольших файлов.
// Для больших файлов используйте потоковую загрузку, а не bytes.Buffer.
func uploadFile(uploadURL, filePath, token string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	const maxSize = 20 << 20 // Лимит именно примера — 20 МиБ, не лимит MAX.
	if !info.Mode().IsRegular() || info.Size() > maxSize {
		return fmt.Errorf("нужен обычный файл размером до 20 МиБ")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return err
	}
	n, err := io.Copy(part, io.LimitReader(file, maxSize+1))
	if err != nil {
		return err
	}
	if n > maxSize {
		return fmt.Errorf("файл превышает 20 МиБ")
	}
	if err := writer.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, uploadURL, &body)
	if err != nil {
		return err
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("загрузка разрешена только по HTTPS")
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	httpClient := &http.Client{
		Timeout: 60 * time.Second,
		// Не передаём токен на другой адрес при перенаправлении.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("сервер загрузки вернул HTTP %d", response.StatusCode)
	}
	return nil
}
