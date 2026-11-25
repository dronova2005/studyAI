# 1. поднять PostgreSQL
docker compose up -d

# 2. зависимости
go mod tidy

# 3. .env
cp .env.example .env

# 4. запуск (применяет миграции, если APP_ENV=dev — и seed)
go run ./cmd/server

# 5. проверка
curl -s http://localhost:8080/api/health
# → {"status":"ok","db":"ok"}

# 6. вход
curl -s -c cookies.txt -X POST http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"teacher@example.com","password":"password123"}'

# 7. генерация через FakeProvider
curl -s -b cookies.txt -X POST http://localhost:8080/api/generate \
  -H 'Content-Type: application/json' \
  -d '{"topic":"Индексы в PostgreSQL","level":"intermediate","type":"test","question_count":5}'