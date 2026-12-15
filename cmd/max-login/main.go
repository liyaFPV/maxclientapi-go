// max-login выполняет однократный вход для последующего запуска бота без браузера.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	maxclientapi "github.com/liyaFPV/maxclientapi-go"
)

func main() {
	path := flag.String("session", "max-session.json", "путь для сохранения сессии")
	listen := flag.String("listen", "127.0.0.1:0", "адрес HTTP-сервера входа")
	publicURL := flag.String("public-url", "", "внешний адрес страницы, например https://login.example.com")
	timeout := flag.Duration("timeout", 5*time.Minute, "время ожидания входа")
	force := flag.Bool("force", false, "заменить существующий файл сессии")
	flag.Parse()
	if _, err := os.Lstat(*path); err == nil && !*force {
		log.Fatal("Файл уже существует. Для повторного входа используйте -force.")
	} else if err != nil && !os.IsNotExist(err) {
		log.Fatal(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	login, err := maxclientapi.LoginMax(ctx, maxclientapi.LoginOptions{
		ListenAddress: *listen,
		PublicURL:     *publicURL,
		Timeout:       *timeout,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer login.Close()
	fmt.Println("Откройте ссылку и подтвердите QR в приложении MAX:", login.URL)
	session, err := login.Wait(ctx)
	if err != nil {
		log.Print(err)
		return
	}
	if err := session.Save(*path); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Сессия сохранена: %s. Храните этот файл в секрете.\n", *path)
}
