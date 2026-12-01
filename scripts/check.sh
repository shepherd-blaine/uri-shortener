#!/usr/bin/env bash
set -euo pipefail

base_url="${1:-http://localhost:8080}"
base_url="${base_url%/}"

for tool in curl jq; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "Для проверки нужен $tool" >&2
        exit 1
    fi
done


tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT

body="$tmp_dir/body"
headers="$tmp_dir/headers"

user_one="$tmp_dir/user-one.cookies"
user_two="$tmp_dir/user-two.cookies"

shorten_url="$base_url/api/shorten"
user_urls_url="$base_url/api/user/urls"

original='https://example.com/some/long/path?source=check&lang=ru'
payload=$(jq -nc --arg url "$original" '{url: $url}')


section() {
    printf '\n=== %s ===\n' "$1"
}

fail() {
    printf '\nОШИБКА: %s\n' "$1" >&2
    exit 1
}

show_response_body() {
    echo 'Тело ответа:'

    if [[ ! -s "$body" ]]; then
        echo '  (пусто)'
    elif jq -e . "$body" >/dev/null 2>&1; then
        jq . "$body"
    else
        cat "$body"
        printf '\n'
    fi
}

expect_status() {
    local expected="$1"
    local method="$2"
    local target="$3"
    shift 3

    local actual
    local response_location

    printf '\nЗапрос: %s %s\n' "$method" "$target"

    if ! actual=$(curl \
        --silent \
        --show-error \
        --connect-timeout 3 \
        --max-time 10 \
        --request "$method" \
        --output "$body" \
        --dump-header "$headers" \
        --write-out '%{http_code}' \
        "$@" \
        "$target"); then
        fail "Не удалось выполнить запрос: $method $target"
    fi

    printf 'Ответ: HTTP %s (ожидался %s)\n' "$actual" "$expected"

    response_location=$(awk '
        tolower($1) == "location:" {
            sub(/\r$/, "", $2)
            print $2
        }
    ' "$headers")

    if [[ -n "$response_location" ]]; then
        printf 'Location: %s\n' "$response_location"
    fi

    if [[ "$actual" != 307 || "$actual" != "$expected" ]]; then
        show_response_body
    fi

    if [[ "$actual" != "$expected" ]]; then
        if [[ "$target" != "$base_url/"* ]]; then
            echo "Адрес короткой ссылки отличается от адреса проверки: $base_url" >&2
            echo 'Проверьте BASE_URL в настройках сервиса и перезапустите его.' >&2
        fi

        fail "Ожидался HTTP $expected, получен $actual: $method $target"
    fi
}

assert_user_link() {
    local expected_short="$1"

    jq -e \
        --arg short "$expected_short" \
        --arg original "$original" \
        '
            length == 1
            and .[0].short_url == $short
            and .[0].original_url == $original
        ' \
        "$body" >/dev/null \
        || fail "Список должен содержать одну ссылку: $expected_short -> $original"
}


section 'Настройки проверки'
printf 'Адрес сервиса: %s\n' "$base_url"
printf 'Создание ссылки: %s\n' "$shorten_url"
printf 'Список ссылок: %s\n' "$user_urls_url"


section 'Создание ссылки для первого пользователя'
printf 'Сохраняем URL: %s\n' "$original"
printf 'JSON запроса: %s\n' "$payload"

expect_status 201 POST "$shorten_url" \
    --cookie-jar "$user_one" \
    --header 'Content-Type: application/json' \
    --data "$payload"

short_url=$(jq -er '.result | select(type == "string" and length > 0)' "$body")
cookie_value=$(awk '$6 == "user_id" {print $7}' "$user_one")

[[ -n "$cookie_value" ]] || fail 'Сервис не выдал cookie user_id'

printf 'Полный адрес короткой ссылки: %s\n' "$short_url"
printf 'ID первого пользователя: %s\n' "${cookie_value%%:*}"
echo 'OK: ссылка создана, cookie выдана'


section 'Переход по полученной короткой ссылке'
printf 'Ожидаемый адрес перенаправления: %s\n' "$original"

expect_status 307 GET "$short_url"

location=$(awk '
    tolower($1) == "location:" {
        sub(/\r$/, "", $2)
        print $2
    }
' "$headers")

[[ "$location" == "$original" ]] \
    || fail "Неверный Location: ожидался $original, получен $location"

echo 'OK: редирект ведёт на исходный URL'


section 'Ссылки первого пользователя'
printf 'Ожидаем запись: %s -> %s\n' "$short_url" "$original"

expect_status 200 GET "$user_urls_url" \
    --cookie "$user_one"

assert_user_link "$short_url"
echo 'OK: пользователь видит свою ссылку'


section 'Новый пользователь без ссылок'
expect_status 204 GET "$user_urls_url" \
    --cookie-jar "$user_two"

[[ ! -s "$body" ]] || fail 'Ответ 204 должен быть без тела'

other_cookie_value=$(awk '$6 == "user_id" {print $7}' "$user_two")
[[ -n "$other_cookie_value" ]] || fail 'Сервис не выдал cookie второму пользователю'

printf 'ID второго пользователя: %s\n' "${other_cookie_value%%:*}"
echo 'Повторяем запрос с полученной cookie:'

expect_status 204 GET "$user_urls_url" \
    --cookie "$user_two"

[[ ! -s "$body" ]] || fail 'Ответ 204 должен быть без тела'
echo 'OK: у нового пользователя пустая история'


section 'Разделение ссылок двух пользователей'
printf 'Второй пользователь сохраняет URL: %s\n' "$original"
printf 'JSON запроса: %s\n' "$payload"

expect_status 201 POST "$shorten_url" \
    --cookie "$user_two" \
    --header 'Content-Type: application/json' \
    --data "$payload"

other_url=$(jq -er '.result | select(type == "string" and length > 0)' "$body")
printf 'Полный адрес второй короткой ссылки: %s\n' "$other_url"

[[ "$other_url" != "$short_url" ]] \
    || fail 'Разные сокращения получили одинаковый короткий URL'

printf '\nОжидаем у второго пользователя: %s -> %s\n' "$other_url" "$original"

expect_status 200 GET "$user_urls_url" \
    --cookie "$user_two"

assert_user_link "$other_url"

printf '\nОжидаем у первого пользователя: %s -> %s\n' "$short_url" "$original"

expect_status 200 GET "$user_urls_url" \
    --cookie "$user_one"

assert_user_link "$short_url"
echo 'OK: ссылки пользователей разделены'


section 'Подмена подписи cookie'
user_id="${cookie_value%%:*}"
signature="${cookie_value#*:}"

if [[ "${signature:0:1}" == 0 ]]; then
    signature="1${signature:1}"
else
    signature="0${signature:1}"
fi

printf 'Меняем подпись cookie пользователя: %s\n' "$user_id"

expect_status 204 GET "$user_urls_url" \
    --cookie "user_id=$user_id:$signature"

[[ ! -s "$body" ]] || fail 'Ответ 204 должен быть без тела'

awk '
    tolower($1) == "set-cookie:" && $2 ~ /^user_id=/ { found = 1 }
    END { exit !found }
' "$headers" || fail 'После подмены подписи не выдана новая cookie'

echo 'OK: подменённая подпись отвергнута, выдана новая cookie'


section 'Некорректные запросы'
echo 'Пустая cookie:'

expect_status 401 GET "$user_urls_url" \
    --cookie 'user_id='

printf '\nCookie без подписи:\n'

expect_status 401 GET "$user_urls_url" \
    --cookie 'user_id=broken'

printf '\nНеизвестный короткий ID:\n'
expect_status 404 GET "$base_url/unknown-id"

printf '\nJSON запроса с относительным URL: %s\n' '{"url":"/relative"}'

expect_status 400 POST "$shorten_url" \
    --header 'Content-Type: application/json' \
    --data '{"url":"/relative"}'

printf '\nНекорректный JSON запроса: %s\n' '{'

expect_status 400 POST "$shorten_url" \
    --header 'Content-Type: application/json' \
    --data '{'

echo 'OK: некорректные запросы обработаны'

printf '\nВсе проверки пройдены\n'
