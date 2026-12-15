# Публикация fork в liyaFPV

Локально уже подготовлены модуль и импорты для
`github.com/liyaFPV/maxclientapi-go`. Репозиторий на GitHub, коммит, теги и push
этой подготовкой не создаются. Исходная история Git и лицензия MIT сохранены.

## 1. Создайте fork

На странице https://github.com/arsrus721/maxclientapi-go нажмите **Fork**:

- Owner: `liyaFPV`;
- Repository name: `maxclientapi-go`.

Или выполните из каталога проекта через GitHub CLI:

```sh
gh repo fork arsrus721/maxclientapi-go --clone=false --remote=false
```

Команда создаёт публичный fork в текущем авторизованном аккаунте GitHub.
Перед запуском проверьте аккаунт командой `gh auth status`.

## 2. Настройте remotes

Сейчас `origin` указывает на исходный репозиторий. После создания fork:

```sh
git remote rename origin upstream
git remote add origin https://github.com/liyaFPV/maxclientapi-go.git
git remote -v
```

Выполняйте переименование только один раз. Если remotes уже настроены,
не повторяйте команды: проверьте существующие адреса.

## 3. Проверьте проект

```sh
go test -race ./...
go vet ./...
go build ./...
git status --short
git diff --check
git diff
```

Не добавляйте сессии, токены и `.env`. Стандартные имена `max-session*.json`
уже исключены через `.gitignore`; нестандартные имена добавьте самостоятельно.
После публикации удаление секрета из последнего коммита не удаляет его из истории.

## 4. Создайте коммит и отправьте

Просмотрите также новые файлы: `git diff` без `--no-index` не показывает их содержимое.
Добавляйте именно файлы проекта, не секреты:

```sh
git add .gitignore .github/workflows/go.yml go.mod go.sum main.go
git add auth.go auth_test.go login.go login_test.go protocol.go protocol_test.go
git add session.go session_test.go cmd/max-login/main.go
git add README.md API.md FORK.md example_code/example.go example_code/README.md
git diff --cached --stat
git diff --cached
git commit -m "Add QR login page, saved sessions and binary MAX transport"
git push -u origin HEAD
```

Если Git требует имя/email, настройте собственные значения перед коммитом.
`HEAD` отправляет текущую ветку; название можно проверить через `git branch --show-current`.

## 5. Использование из другого Go-проекта

После push:

```sh
go get github.com/liyaFPV/maxclientapi-go@latest
```

```go
import maxclientapi "github.com/liyaFPV/maxclientapi-go"
```

Соблюдайте регистр `liyaFPV`: Go сравнивает пути модулей с учётом регистра.
До создания релизного тега Go может использовать псевдоверсию на основе коммита.
Не публикуйте стабильный релиз до проверки входа и сообщений на реальном аккаунте.

## Что проверяет GitHub Actions

Workflow `.github/workflows/go.yml` запускает форматирование, `go vet`, тесты
с race detector и сборку. Аккаунт MAX и секреты для этих тестов не нужны.
Успех CI не доказывает совместимость всех операций с действующим сервером MAX.

## Лицензия и готовность

Уведомление `Copyright (c) 2025 arsrus721` нельзя удалять из MIT-лицензии
исходного проекта. Автоматизация работает от пользовательского аккаунта,
это не официальный Bot API. Текущие ограничения, включая `Stop`, переподключение,
подтверждения доставки и поддержку вложений, перечислены в [API.md](API.md).
