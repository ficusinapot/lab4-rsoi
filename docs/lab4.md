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
`helm/service` и запускает приёмочный сценарий `v2` через штатный
`education/autograding@v1`. Результат смотри в шаге Autograding.

Чтобы повторить вручную из корня проекта, установите Docker Compose, Helm 3,
kubectl, yq v4, jq и Newman. Используйте тот же кластер и переменные, что и в CI.

```bash
export IMAGE_PREFIX='<учётная-запись-Docker-Hub>/'
export IMAGE_TAG="$(git rev-parse HEAD)"
export GATEWAY_URL='http://<адрес-Ingress>'
docker login --username "${IMAGE_PREFIX%/}"
docker compose build --push
scripts/deploy-k8s.sh
scripts/prepare-classroom.sh test
curl -fsS "${GATEWAY_URL%/}/manage/health"
(
  set -e
  environment=v2/postman/environment.json
  backup=$(mktemp)
  cp "$environment" "$backup"
  trap 'mv "$backup" "$environment"' EXIT
  jq --arg url "${GATEWAY_URL%/}" '(.values[] | select(.key == "baseUrl")).value = $url' \
    "$backup" > "$environment"
  bash scripts/test-script.sh v2 loyalty test
)
```

Штатный `scripts/test-script.sh` и Postman-файлы `v2` взяты из шаблона.
Скрипт запускается из корня проекта и дважды отключает и включает loyalty.
Если запрос на уменьшение счётчика при отмене брони
завершился ошибкой установления соединения, HTTP-клиент помечает запрос как
неотправленный. Адаптер ставит уменьшение счётчика в очередь, а фоновый
воркер повторяет отложенные обновления
каждые 500 мс. Интервал задаётся параметром `loyalty_retry_interval`.
Перезапуск gateway теряет отложенные операции.


[Описание API и правила бронирования варианта v2](../v2/README.md).
