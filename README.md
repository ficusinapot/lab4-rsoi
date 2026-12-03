# ЛР №4. Деплой Hotels Booking System в Cloud.ru

Вариант `v2`. Приложение из ЛР №2 состоит из четырёх Go-сервисов.
В кластере внешние запросы идут через Ingress в gateway. У reservation,
payment и loyalty отдельные базы и роли в одном PostgreSQL.

## 1. Локальная проверка

```bash
docker compose up -d --build --wait
scripts/prepare-classroom.sh
curl -fsS http://127.0.0.1:8080/manage/health
```

## 2. Подготовка Cloud.ru и GitHub Classroom

1. Создайте кластер Evolution Managed Kubernetes и группу узлов в консоли
   Cloud.ru. Для GitHub-hosted runner нужен доступный извне Kubernetes API.
2. Установите плагины Ingress Nginx и CSI Driver. Проверьте, что у контроллера
   есть внешний адрес, а у кластера есть StorageClass по умолчанию.
3. Подключитесь по kubeconfig Cloud.ru и подготовьте namespace с доступом CI.

   ```bash
   kubectl get nodes,ingressclass,storageclass
   kubectl get services -A
   kubectl create namespace test
   kubectl apply -f k8s/classroom-access.yaml
   ```

4. Подготовьте репозиторий задания из GitHub Classroom и четыре публичных
   репозитория Docker Hub с именами `lab2-gateway`, `lab2-reservation`,
   `lab2-payment` и `lab2-loyalty`.
5. Задайте настройки в **Settings → Secrets and variables → Actions**.

   | Тип | Имя | Значение |
   | --- | --- | --- |
   | Variable | `DOCKERHUB_USERNAME` | Имя пользователя Docker Hub |
   | Variable | `GATEWAY_URL` | Внешний URL контроллера Ingress, например `http://203.0.113.10` |
   | Variable | `INGRESS_CLASS` | Имя класса из `kubectl get ingressclass`, по умолчанию `nginx` |
   | Secret | `DOCKERHUB_TOKEN` | Токен Docker Hub с правом Repo Read & Write для публикации |
   | Secret | `KUBE_CONFIG` | Kubeconfig с адресом API, CA и токеном ServiceAccount `classroom` из namespace `test` |

   Для kubeconfig CI используйте тот же API-сервер и данные CA, что в локальном
   kubeconfig. В записи пользователя задайте `token` вместо `exec`, а в
   контексте namespace `test`. Получить токен можно командой
   `kubectl -n test create token classroom --duration=24h`. Срок действия
   ограничивает API кластера. Обновляйте секрет перед прогоном после истечения токена.

[Доступ к кластеру](https://cloud.ru/docs/kubernetes-evolution/ug/topics/faq__cluster__kubeconfig) ·
[Установка плагинов](https://cloud.ru/docs/kubernetes-evolution/ug/topics/guides__addons__add) ·
[Классы хранилищ](https://cloud.ru/docs/kubernetes-evolution/ug/topics/guides__persistent-volumes__storage-class)

## 3. Деплой и проверка

При пуше в основную ветку workflow собирает и тестирует Go-модули,
публикует образы с тегом SHA коммита, разворачивает четыре релиза из
`helm/service` и запускает приёмочный сценарий `v2` через Newman.

Чтобы повторить вручную из корня проекта, установите Docker Compose, Helm 3,
kubectl, yq v4 и Newman. Используйте тот же кластер и переменные, что и в CI.

```bash
export IMAGE_PREFIX='<учётная-запись-Docker-Hub>/'
export IMAGE_TAG="$(git rev-parse HEAD)"
export GATEWAY_URL='http://<адрес-Ingress>'
docker login --username "${IMAGE_PREFIX%/}"
docker compose build --push
scripts/deploy-k8s.sh
scripts/prepare-classroom.sh test
curl -fsS "${GATEWAY_URL%/}/manage/health"
scripts/test-script.sh v2 loyalty test
```

Сценарий запускает коллекцию `v2`, дважды отключает loyalty и дожидается
его восстановления. Если запрос на уменьшение счётчика при отмене брони
завершился ошибкой установления соединения, gateway хранит его в памяти и повторяет
при следующем чтении лояльности пользователя. Перезапуск gateway теряет
отложенные операции.

---

## Hotels Booking System

Реализация сервиса: [Reservation Service](docs/reservation.md).

Система предоставляет пользователю сервис поиска и бронирования отелей на интересующие даты. В зависимости от количества
заказов система лояльности дает скидку пользователю на новые бронирования.

### Структура Базы Данных

#### Reservation Service

Сервис запускается на порту 8070.

```sql
CREATE TABLE reservation
(
    id              SERIAL PRIMARY KEY,
    reservation_uid uuid UNIQUE NOT NULL,
    username        VARCHAR(80) NOT NULL,
    payment_uid     uuid        NOT NULL,
    hotel_id        INT REFERENCES hotels (id),
    status          VARCHAR(20) NOT NULL
        CHECK (status IN ('PAID', 'CANCELED')),
    start_date      TIMESTAMP WITH TIME ZONE,
    end_data        TIMESTAMP WITH TIME ZONE
);

CREATE TABLE hotels
(
    id        SERIAL PRIMARY KEY,
    hotel_uid uuid         NOT NULL UNIQUE,
    name      VARCHAR(255) NOT NULL,
    country   VARCHAR(80)  NOT NULL,
    city      VARCHAR(80)  NOT NULL,
    address   VARCHAR(255) NOT NULL,
    stars     INT,
    price     INT          NOT NULL
);
```

#### Payment Service

Сервис запускается на порту 8060.

```sql
CREATE TABLE payment
(
    id          SERIAL PRIMARY KEY,
    payment_uid uuid        NOT NULL,
    status      VARCHAR(20) NOT NULL
        CHECK (status IN ('PAID', 'CANCELED')),
    price       INT         NOT NULL
);
```

#### Loyalty Service

Сервис запускается на порту 8050.

```sql
CREATE TABLE loyalty
(
    id                SERIAL PRIMARY KEY,
    username          VARCHAR(80) NOT NULL UNIQUE,
    reservation_count INT         NOT NULL DEFAULT 0,
    status            VARCHAR(80) NOT NULL DEFAULT 'BRONZE'
        CHECK (status IN ('BRONZE', 'SILVER', 'GOLD')),
    discount          INT         NOT NULL
);
```

### Описание API

#### Получить список отелей

```http request
GET {{baseUrl}}/api/v1/hotels&page={{page}}&size={{size}}
```

#### Получить полную информацию о пользователе

Возвращается информация о бронированиях и статусе в системе лояльности.

```http request
GET {{baseUrl}}/api/v1/me
X-User-Name: {{username}}
```

#### Информация по всем бронированиям пользователя

```http request
GET {{baseUrl}}/api/v1/reservations
X-User-Name: {{username}}
```

#### Информация по конкретному бронированию

При запросе требуется проверить, что бронирование принадлежит пользователю.

```http request
GET {{baseUrl}}/api/v1/reservations/{{reservationUid}}
X-User-Name: {{username}}
```

#### Забронировать отель

Пользователь вызывает метод `GET {{baseUrl}}/api/v1/hotels` и выбирает нужный отель и в запросе на бронирование
передает:

* `hotelUid` (UUID отеля) – берется из запроса `/hotels`;
* `startDate` и `endDate` (дата начала и конца бронирования) – задается пользователем.

Система проверяет, что отель с таким `hotelUid` существует. Считаем что в отеле бесконечное количество мест.

Считается количество ночей (`endDate` – `startDate`), вычисляется общая сумма бронирования, выполняется обращение в
Loyalty Service и получается скидка в зависимости от статуса клиента:

* BRONZE – 5%
* SILVER – 7%
* GOLD – 10%

После применения скидки выполняется запрос в Payment Service и создается новая запись об оплате. После этого выполняется
обращение в сервис Loyalty Service, увеличивается счетчик бронирований. По-умолчанию у клиента статус `BRONZE`,
статус `SILVER` присваивается после 10 бронирований, `GOLD` после 20.

```http request
POST {{baseUrl}}/api/v1/reservations
Content-Type: application/json
X-User-Name: {{username}}

{
  "hotelUid": "049161bb-badd-4fa8-9d90-87c9a82b0668",
  "startDate": "2021-10-08",
  "endDate": "2021-10-11"
}
```

#### Отменить бронирование

* Статус бронирования помечается как `CANCELED`.
* В Payment Service запись об оплате помечается отмененной (статус `CANCELED`).
* Loyalty Service уменьшается счетчик бронирований. Так же возможно понижение статуса лояльности, если счетчик стал ниже
  границы уровня.

```http request
DELETE {{baseUrl}}/api/v1/reservations/{{reservationUid}}
X-User-Name: {{username}}
```

#### Получить информацию о статусе в программе лояльности

```http request
GET {{baseUrl}}/api/v1/loyalty
X-User-Name: {{username}}
```

Описание в формате [OpenAPI](%5Binst%5D%5Bv2%5D%20Hotels%20Booking%20System.yml).

### Данные для тестов

Создать данные для тестов:

```yaml
hotels:
  – id: 1
    hotelUid: "049161bb-badd-4fa8-9d90-87c9a82b0668"
    name: "Ararat Park Hyatt Moscow"
    country: "Россия"
    city: "Москва"
    address: "Неглинная ул., 4"
    stars: 5,
    price: 10000

loyalty:
  - id: 1
    username: "Test Max"
    reservation_count: 25
    status: "GOLD"
    discount: 10
```

## Реализация и запуск

Запуск четырёх сервисов, внутренние HTTP-контракты и проверки описаны
в [docs/services.md](docs/services.md). Детали Reservation —
в [docs/reservation.md](docs/reservation.md).
